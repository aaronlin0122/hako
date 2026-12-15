package setup

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The shell's own shortcut writer, so the link carries the ID list and
// everything else Start and Search expect of an installed program.
var (
	clsidShellLink   = windows.GUID{Data1: 0x00021401, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLinkW    = windows.GUID{Data1: 0x000214F9, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersistFile   = windows.GUID{Data1: 0x0000010B, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	procCoCreateInst = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
)

// Slots in the interfaces' method tables.
const (
	slotQueryInterface  = 0
	slotRelease         = 2
	slotSetWorkingDir   = 9
	slotSetIconLocation = 17
	slotSetPath         = 20
	slotSave            = 6 // IPersistFile
)

// comObject is a COM interface pointer's target: its method table first.
type comObject struct{ methods *[32]uintptr }

// call invokes method slot of the COM object obj.
func call(obj *comObject, slot int, args ...uintptr) error {
	hr, _, _ := syscall.SyscallN(obj.methods[slot], append([]uintptr{uintptr(unsafe.Pointer(obj))}, args...)...)
	if int32(hr) < 0 {
		return fmt.Errorf("COM method %d: %w", slot, syscall.Errno(hr))
	}
	return nil
}

// writeShortcut writes a shortcut at path that starts target. Windows
// Search finds Start menu entries by their file name.
func writeShortcut(path, target string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil {
		defer windows.CoUninitialize()
	}

	var link *comObject
	hr, _, _ := procCoCreateInst.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, windows.CLSCTX_INPROC_SERVER,
		uintptr(unsafe.Pointer(&iidShellLinkW)), uintptr(unsafe.Pointer(&link)))
	if int32(hr) < 0 {
		return fmt.Errorf("create shell link: %w", syscall.Errno(hr))
	}
	defer call(link, slotRelease)

	// The strings stay reachable until the calls are done: as uintptrs
	// alone, the collector could free them first.
	var keep []*uint16
	defer runtime.KeepAlive(&keep)
	str := func(s string) uintptr {
		p, _ := windows.UTF16PtrFromString(s)
		keep = append(keep, p)
		return uintptr(unsafe.Pointer(p))
	}
	if err := call(link, slotSetPath, str(target)); err != nil {
		return err
	}
	if err := call(link, slotSetWorkingDir, str(filepath.Dir(target))); err != nil {
		return err
	}
	if err := call(link, slotSetIconLocation, str(target), 0); err != nil {
		return err
	}

	var file *comObject
	if err := call(link, slotQueryInterface, uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(&file))); err != nil {
		return err
	}
	defer call(file, slotRelease)
	return call(file, slotSave, str(path), 1)
}

// KeepShortcut puts back this user's Start menu entry when the running
// hako.exe is the installed one; the tray icon calls it at each login, so
// an entry that went missing, or one an older hako wrote, is renewed.
func KeepShortcut() {
	self, err := os.Executable()
	if err != nil {
		return
	}
	dir, err := installDir()
	if err != nil || !samePath(filepath.Dir(self), dir) {
		return
	}
	if link, err := shortcutPath(); err == nil {
		_ = writeShortcut(link, filepath.Join(dir, "hako.exe"))
	}
}
