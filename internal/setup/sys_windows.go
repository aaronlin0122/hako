//go:build windows

package setup

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/aaronlin0122/hako/internal/tray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	shell32            = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteEx = shell32.NewProc("ShellExecuteExW")
	iphlpapi           = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetTCPTable    = iphlpapi.NewProc("GetExtendedTcpTable")
)

// errCancelled is a declined UAC prompt.
var errCancelled = errors.New("cancelled")

// shellExecuteInfo is SHELLEXECUTEINFOW.
type shellExecuteInfo struct {
	size       uint32
	mask       uint32
	_          uintptr // hwnd
	verb       *uint16
	file       *uint16
	parameters *uint16
	_          *uint16 // directory
	show       int32
	_          [4]uintptr // instApp, idList, class, keyClass
	_          uint32     // hotKey
	_          uintptr    // icon
	process    windows.Handle
}

// elevated starts exe with args as administrator, which shows the UAC
// prompt, and returns the new process. errCancelled means the prompt was
// declined.
func elevated(exe string, args ...string) (windows.Handle, error) {
	const seeMaskNoCloseProcess, seeMaskNoAsync = 0x40, 0x100
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return 0, err
	}
	params, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(args))
	if err != nil {
		return 0, err
	}
	info := shellExecuteInfo{mask: seeMaskNoCloseProcess | seeMaskNoAsync, verb: verb, file: file,
		parameters: params, show: windows.SW_SHOWNORMAL}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, err := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return 0, errCancelled
		}
		return 0, err
	}
	return info.process, nil
}

// runElevated runs exe with args as administrator and waits for it,
// returning its exit code.
func runElevated(exe string, args ...string) (uint32, error) {
	proc, err := elevated(exe, args...)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(proc)
	if _, err := windows.WaitForSingleObject(proc, windows.INFINITE); err != nil {
		return 0, err
	}
	var code uint32
	err = windows.GetExitCodeProcess(proc, &code)
	return code, err
}

// waitExit waits up to d for process pid to end.
func waitExit(pid int, d time.Duration) {
	proc, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return // gone already
	}
	defer windows.CloseHandle(proc)
	_, _ = windows.WaitForSingleObject(proc, uint32(d.Milliseconds()))
}

// portFree reports whether nothing listens on port.
func portFree(port int) bool {
	ln, err := net.Listen("tcp", ":"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	ln.Close()
	return true
}

// portOwner returns the process listening on port, IPv4 or IPv6.
func portOwner(port int) (uint32, bool) {
	const tcpTableOwnerPIDListener = 3
	for _, af := range []struct {
		family, rowSize, portAt, pidAt int
	}{
		{windows.AF_INET, 24, 8, 20},
		{windows.AF_INET6, 56, 20, 52},
	} {
		// The table can grow between asking its size and reading it: then
		// the call says so with the new size, and is made again.
		var size uint32
		procGetTCPTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, uintptr(af.family), tcpTableOwnerPIDListener, 0)
		var buf []byte
		for try := 0; size > 0 && try < 5; try++ {
			buf = make([]byte, size)
			r, _, _ := procGetTCPTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0,
				uintptr(af.family), tcpTableOwnerPIDListener, 0)
			if r == 0 {
				break
			}
			buf = nil
			if syscall.Errno(r) != windows.ERROR_INSUFFICIENT_BUFFER {
				break
			}
		}
		if len(buf) < 4 {
			continue
		}
		n := int(binary.LittleEndian.Uint32(buf))
		for i := range n {
			row := buf[4+i*af.rowSize:]
			if len(row) < af.rowSize {
				break
			}
			// The port is in network byte order in the low two bytes.
			if p := int(row[af.portAt])<<8 | int(row[af.portAt+1]); p == port {
				return binary.LittleEndian.Uint32(row[af.pidAt:]), true
			}
		}
	}
	return 0, false
}

// processImage returns the path of the program process pid runs.
func processImage(pid uint32) string {
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(proc)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(proc, 0, &buf[0], &size); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}

// kill ends process pid and waits for it to go.
func kill(pid uint32) error {
	proc, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(proc)
	if err := windows.TerminateProcess(proc, 1); err != nil {
		return err
	}
	_, err = windows.WaitForSingleObject(proc, 5000)
	return err
}

// processesIn lists the processes, other than this one and the service's
// (session 0), that run a program in dir: tray icons.
func processesIn(dir string) []uint32 {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	var out []uint32
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		var session uint32
		if entry.ProcessID == uint32(os.Getpid()) ||
			windows.ProcessIdToSessionId(entry.ProcessID, &session) != nil || session == 0 {
			continue
		}
		if img := processImage(entry.ProcessID); img != "" && samePath(filepath.Dir(img), dir) {
			out = append(out, entry.ProcessID)
		}
	}
	return out
}

// samePath compares Windows paths, which ignore case.
func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// hakoAt returns the version of the hako listening on addr, if one
// answers there.
func hakoAt(addr string) (string, bool) {
	st, ok := statusAt(addr)
	return st.Version, ok
}

// statusAt asks what answers on addr, and reports whether it is hako.
func statusAt(addr string) (hakoStatus, bool) {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(tray.LocalURL(addr) + "/api/system/status")
	if err != nil {
		return hakoStatus{}, false
	}
	defer resp.Body.Close()
	var st hakoStatus
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&st); err != nil ||
		st.SetupRequired == nil && !st.Starting {
		return hakoStatus{}, false
	}
	return st, true
}

// openBrowser opens url in the default browser.
func openBrowser(url string) {
	verb, _ := windows.UTF16PtrFromString("open")
	target, _ := windows.UTF16PtrFromString(url)
	_ = windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL)
}

// startDetached starts exe with args as a process of its own.
func startDetached(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// removeWhenClosed deletes path, the hako.exe that was downloaded, once
// this process has ended: a running file cannot be deleted, so a hidden
// cmd.exe tries every second for ten seconds. Paths on Windows cannot
// hold a double quote, so quoting is safe.
func removeWhenClosed(path string) error {
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       fmt.Sprintf(`cmd.exe /d /q /c for /l %%i in (1,1,10) do @(ping -n 2 127.0.0.1 >nul & del /f /q "%s" 2>nul)`, path),
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// copyFile copies src to dst through a temporary file next to dst.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		// On disk before it is renamed into place: a power cut must not
		// leave an empty hako.exe.
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// deleteOnReboot has Windows remove path the next time it starts: a program
// cannot remove its own file while it runs.
// deleteTreeOnReboot marks dir and everything in it for deleting at the
// next restart, what is in a folder before the folder.
func deleteTreeOnReboot(dir string) {
	var paths []string
	_ = filepath.WalkDir(dir, func(p string, _ fs.DirEntry, err error) error {
		if err == nil {
			paths = append(paths, p)
		}
		return nil
	})
	for _, p := range slices.Backward(paths) {
		deleteOnReboot(p)
	}
}

func deleteOnReboot(path string) {
	p, err := windows.UTF16PtrFromString(path)
	if err == nil {
		_ = windows.MoveFileEx(p, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
	}
}

// The per-user parts: the tray icon at login and the Start menu shortcut.
const (
	runKey      = `Software\Microsoft\Windows\CurrentVersion\Run`
	trayRunName = "hako-tray"
)

func addUserItems(exe string, trayArgs []string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if err := key.SetStringValue(trayRunName, windows.ComposeCommandLine(append([]string{exe}, trayArgs...))); err != nil {
		return err
	}
	link, err := shortcutPath()
	if err != nil {
		return err
	}
	return writeShortcut(link, exe)
}

func removeUserItems() {
	if key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE); err == nil {
		_ = key.DeleteValue(trayRunName)
		key.Close()
	}
	if link, err := shortcutPath(); err == nil {
		_ = os.Remove(link)
	}
}

// shortcutPath is hako's entry in this user's Start menu.
func shortcutPath() (string, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "hako.lnk"), nil
}

// The entry in Settings → Apps → Installed apps.
const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\hako`

func writeUninstallEntry(exe, version string) error {
	key, _, err := registry.CreateKey(registry.LOCAL_MACHINE, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	for name, value := range map[string]string{
		"DisplayName":     "hako",
		"Publisher":       "hako",
		"DisplayIcon":     exe + ",0",
		"InstallLocation": filepath.Dir(exe),
		"UninstallString": windows.ComposeCommandLine([]string{exe, "uninstall"}),
	} {
		if err := key.SetStringValue(name, value); err != nil {
			return err
		}
	}
	for name, value := range map[string]uint32{"NoModify": 1, "NoRepair": 1} {
		if err := key.SetDWordValue(name, value); err != nil {
			return err
		}
	}
	return noteVersion(key, filepath.Dir(exe), version)
}

func openKey() (registry.Key, error) {
	return registry.OpenKey(registry.LOCAL_MACHINE, uninstallKey, registry.SET_VALUE)
}

func deleteKey() error {
	err := registry.DeleteKey(registry.LOCAL_MACHINE, uninstallKey)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

// noteVersion keeps the entry's version and size current.
func noteVersion(key registry.Key, dir, version string) error {
	if err := key.SetStringValue("DisplayVersion", strings.TrimPrefix(version, "v")); err != nil {
		return err
	}
	var size int64
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !info.IsDir() {
			size += info.Size()
		}
	}
	return key.SetDWordValue("EstimatedSize", uint32(size/1024))
}

// installedVersion is the version the entry names, "" without one.
func installedVersion() string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, uninstallKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	v, _, err := key.GetStringValue("DisplayVersion")
	if err != nil || v == "" {
		return ""
	}
	return "v" + v
}

// localURL is where this computer opens hako listening on addr: by name,
// as passkeys need, when it listens on every address.
func localURL(addr string) string {
	return strings.Replace(tray.LocalURL(addr), "//127.0.0.1:", "//localhost:", 1)
}
