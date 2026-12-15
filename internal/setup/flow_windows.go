//go:build windows

package setup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"github.com/aaronlin0122/hako/internal/config"
	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/update"
	"github.com/aaronlin0122/hako/internal/winsvc"
)

// Button IDs.
const (
	idInstall = 100 + iota
	idCancel
	idOpen
	idCloseButton
	idKillOld
	idOtherPort
	idUninstall
)

// installDir is where hako lives: always here, never anywhere else.
func installDir() (string, error) {
	pf, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return "", err
	}
	return filepath.Join(pf, "hako"), nil
}

// Launch is what a double-click on hako.exe does. hako runs only as the
// service from Program Files, so a hako.exe anywhere else installs itself,
// updates the installed one, or opens the installed one's site.
func Launch(version string, cfg config.Config) error {
	self, err := os.Executable()
	if err != nil {
		fail(textLaunchFailed, err)
		return err
	}
	exe, args, installed, err := winsvc.Installed()
	if err != nil {
		fail(textLaunchFailed, err)
		return err
	}
	if !installed {
		return firstInstall(self, version, cfg)
	}
	cfg = fromArgs(args, cfg)
	current := installedVersion()
	switch {
	case samePath(self, exe), version == current && answers(exe, cfg.Addr):
		openBrowser(localURL(cfg.Addr))
		return nil
	case update.Newer(current, version):
		if ask(dialog{instruction: fmt.Sprintf(textNewerInstalled, current), content: fmt.Sprintf(textNewerInstalledBody, version),
			buttons: []button{{idOpen, textOpen}, {idCloseButton, textClose}}, cancel: idCloseButton}) == idOpen {
			openBrowser(localURL(cfg.Addr))
		}
		return nil
	}
	// The same version that does not answer is installed again: its file
	// may be broken or gone.
	instruction, content, verb, done := fmt.Sprintf(textUpdateAsk, version), fmt.Sprintf(textUpdateBody, orUnknown(current)),
		textUpdate, textUpdated
	if version == current {
		instruction, content, verb, done = fmt.Sprintf(textRepairAsk, version), textRepairBody, textReinstall, textRepaired
	}
	if ask(dialog{instruction: instruction, content: content,
		buttons: []button{{idInstall, verb}, {idCancel, textCancel}}, shield: idInstall, cancel: idCancel}) != idInstall {
		return nil
	}
	if !runInstall(self, cfg) {
		return nil
	}
	// Where the service runs now: an older one may have lived elsewhere.
	if dir, err := installDir(); err == nil {
		exe = filepath.Join(dir, "hako.exe")
	}
	finish(exe, cfg)
	if ask(dialog{instruction: fmt.Sprintf(done, version), content: textDeleteDownload,
		buttons: []button{{idOpen, textOpen}, {idCloseButton, textClose}}, cancel: idCloseButton}) == idOpen {
		openBrowser(localURL(cfg.Addr))
	}
	_ = removeWhenClosed(self)
	return nil
}

// answers reports whether the installed hako is there and answers on addr.
func answers(exe, addr string) bool {
	if _, err := os.Stat(exe); err != nil {
		return false
	}
	_, ok := hakoAt(addr)
	return ok
}

// firstInstall asks, frees the web port if it must, and installs.
func firstInstall(self, version string, cfg config.Config) error {
	dir, err := installDir()
	if err != nil {
		fail(textLaunchFailed, err)
		return err
	}
	port := portOf(cfg.Addr)
	if !portFree(port) {
		var ok bool
		if port, ok = freePort(port); !ok {
			return nil
		}
		cfg.Addr = ":" + strconv.Itoa(port)
	}
	if ask(dialog{
		instruction: fmt.Sprintf(textInstallAsk, version),
		content:     fmt.Sprintf(textInstallBody, dir),
		details:     fmt.Sprintf(textInstallDetails, cfg.DataDir, localURL(cfg.Addr)),
		buttons:     []button{{idInstall, textInstall}, {idCancel, textCancel}},
		shield:      idInstall, cancel: idCancel,
	}) != idInstall {
		return nil
	}
	if !runInstall(self, cfg) {
		return nil
	}
	exe := filepath.Join(dir, "hako.exe")
	finish(exe, cfg)
	if ask(dialog{instruction: textInstalled, content: textInstalledBody + "\n\n" + textDeleteDownload,
		buttons: []button{{idOpen, textOpen}, {idCloseButton, textClose}}, cancel: idCloseButton}) == idOpen {
		openBrowser(localURL(cfg.Addr))
	}
	_ = removeWhenClosed(self)
	return nil
}

// freePort deals with another program on the web port: an old hako run by
// hand is closed, anything else makes hako use the next free port. It
// returns the port to use, false if the person cancelled.
func freePort(port int) (int, bool) {
	pid, found := portOwner(port)
	if _, isHako := hakoAt(":" + strconv.Itoa(port)); isHako && found {
		if ask(dialog{icon: iconWarning, instruction: textOldRunning,
			content: fmt.Sprintf(textOldRunningBody, port, processImage(pid)),
			buttons: []button{{idKillOld, textKillOld}, {idCancel, textCancel}}, cancel: idCancel}) != idKillOld {
			return 0, false
		}
		if err := kill(pid); err != nil || !waitFree(port) {
			tell(iconError, textOldNotClosed, textOldNotClosedBody)
			return 0, false
		}
		return port, true
	}
	name := textAnotherProgram
	if img := processImage(pid); img != "" {
		name = filepath.Base(img)
	}
	other := port + 1
	for !portFree(other) {
		other++
	}
	if ask(dialog{icon: iconWarning, instruction: fmt.Sprintf(textPortTaken, port),
		content: fmt.Sprintf(textPortTakenBody, name, port, other),
		buttons: []button{{idOtherPort, fmt.Sprintf(textUsePort, other)}, {idCancel, textCancel}}, cancel: idCancel}) != idOtherPort {
		return 0, false
	}
	return other, true
}

func waitFree(port int) bool {
	for range 20 {
		if portFree(port) {
			return true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return false
}

// runInstall runs the administrator part as `hako install` and reports
// whether it worked; it shows its own progress and errors.
func runInstall(self string, cfg config.Config) bool {
	code, err := runElevated(self, "install", "--data", cfg.DataDir, "--addr", cfg.Addr, "--https-addr", cfg.HTTPSAddr)
	if errors.Is(err, errCancelled) {
		return false
	}
	if err != nil {
		fail(textInstallFailed, err)
		return false
	}
	return code == 0
}

// finish adds what belongs to the person installing, which the
// administrator part cannot reach: the tray icon at login, now too, and
// the Start menu entry.
func finish(exe string, cfg config.Config) {
	trayArgs := []string{"tray", "--addr", cfg.Addr}
	if err := addUserItems(exe, trayArgs); err != nil {
		fail(textUserItemsFailed, err)
	}
	// An older tray icon goes; it may run a file an update moved aside.
	for _, pid := range processesIn(filepath.Dir(exe)) {
		_ = kill(pid)
	}
	_ = startDetached(exe, trayArgs...)
}

// Install is the administrator part of installing or updating: it puts
// this hako.exe in Program Files, registers the service, opens the
// firewall and starts hako, showing each step. If an updated hako does not
// start, the one it replaced is put back.
func Install(version string, cfg config.Config) error {
	self, err := os.Executable()
	if err != nil {
		fail(textInstallFailed, err)
		return err
	}
	dir, err := installDir()
	if err != nil {
		fail(textInstallFailed, err)
		return err
	}
	exe := filepath.Join(dir, "hako.exe")
	var firewallErr error
	instruction := textInstalling
	_, _, installedBefore, _ := winsvc.Installed()
	if installedBefore {
		instruction = textUpdating
	}
	err = steps(instruction, []string{textStepCopy, textStepService, textStepFirewall, textStepStart}, func(next func()) error {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := winsvc.Stop(); err != nil {
			return err
		}
		// Stopped: whatever fails from here on starts it again, on the
		// file in place, rather than leave hako off until the next boot.
		again := func(err error) error {
			if installedBefore {
				_ = winsvc.Start()
			}
			return err
		}
		// A running file can be renamed, not replaced: the tray icon may
		// run this one. It goes on the service's next start.
		previous := ""
		if !samePath(self, exe) {
			if _, err := os.Stat(exe); err == nil {
				previous = update.OldName(exe)
				if err := os.Rename(exe, previous); err != nil {
					return again(err)
				}
			}
			if err := copyFile(self, exe); err != nil {
				if previous != "" {
					_ = os.Rename(previous, exe)
				}
				return again(err)
			}
		}
		next()
		// A step that fails from here on leaves hako as it was: the file it
		// replaced back in place and the service started again, or, on a
		// first install, no service left behind to start at every boot
		// and fail.
		undo := func(err error) error {
			if !installedBefore {
				err = errors.Join(err, winsvc.Remove(), deleteKey())
				winsvc.RemoveFirewallRule()
				return err
			}
			if previous != "" {
				if rerr := errors.Join(os.Rename(exe, update.FailedName(exe)), os.Rename(previous, exe)); rerr != nil {
					err = errors.Join(err, rerr)
				} else {
					err = fmt.Errorf("%s：%w", textRolledBack, err)
				}
			}
			return again(err)
		}
		if err := winsvc.Install(exe, []string{"run", "--data", cfg.DataDir, "--addr", cfg.Addr, "--https-addr", cfg.HTTPSAddr}); err != nil {
			return undo(err)
		}
		if err := writeUninstallEntry(exe, version); err != nil {
			return undo(err)
		}
		next()
		// Without the rule hako still runs, for this computer at least:
		// said once it has started, not a reason to stop.
		firewallErr = winsvc.AllowThroughFirewall(exe)
		next()
		if err := startAndWait(cfg, version); err != nil {
			if installedBefore && previous == "" {
				return err // the same file: nothing to put back
			}
			_ = winsvc.Stop()
			return undo(err)
		}
		if previous != "" {
			_ = os.Remove(previous) // the tray may still run it: then a later start removes it
		}
		return nil
	})
	if err != nil {
		fail(textInstallFailed, err)
		return err
	}
	if firewallErr != nil {
		fail(textFirewallFailed, firewallErr)
	}
	return nil
}

// startAndWait starts the service and waits for this version to answer. A
// first start after an update may take a while (database changes, moving
// the library into place), so only a service that stops, or one that never
// answers, failed.
func startAndWait(cfg config.Config, version string) error {
	if err := winsvc.Start(); err != nil {
		return err
	}
	if !answersAs(cfg, version) {
		return fmt.Errorf(textNoAnswer, cfg.LogDir())
	}
	return nil
}

// answersAs waits for the service to answer as version and reports whether
// it did; a service that stops first did not. It waits five minutes for an
// answer, and while the version says it is starting, as the first start
// after an update may take long, up to two hours.
func answersAs(cfg config.Config, version string) bool {
	return waitAnswer(func() (hakoStatus, bool) { return statusAt(cfg.Addr) }, winsvc.Stopped, version,
		5*time.Minute, 2*time.Hour, 500*time.Millisecond)
}

// Answers waits for the installed service, just started, to answer as
// version: an update's restart keeps the new file only then.
func Answers(version string) bool {
	cfg := config.Default()
	if _, args, ok, err := winsvc.Installed(); err == nil && ok {
		cfg = fromArgs(args, cfg)
	}
	return answersAs(cfg, version)
}

// Uninstall is what Settings → Apps runs: it asks, then hands over to a
// copy of hako.exe outside Program Files, run as administrator, which
// removes everything, this file included.
func Uninstall(cfg config.Config) error {
	if _, args, ok, err := winsvc.Installed(); err == nil && ok {
		cfg = fromArgs(args, cfg)
	}
	pressed, purge, err := show(dialog{
		icon:        iconWarning,
		instruction: textUninstallAsk,
		content:     textUninstallBody,
		check:       fmt.Sprintf(textPurgeCheck, cfg.DataDir),
		buttons:     []button{{idUninstall, textUninstall}, {idCancel, textCancel}},
		shield:      idUninstall, cancel: idCancel,
	})
	if err != nil || pressed != idUninstall {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		fail(textUninstallFailed, err)
		return err
	}
	tmp, err := os.MkdirTemp("", "hako-uninstall-")
	if err != nil {
		fail(textUninstallFailed, err)
		return err
	}
	tmpExe := filepath.Join(tmp, "hako.exe")
	if err := copyFile(self, tmpExe); err != nil {
		fail(textUninstallFailed, err)
		return err
	}
	args := []string{"remove", "--wait", strconv.Itoa(os.Getpid()), "--data", cfg.DataDir}
	if purge {
		args = append(args, "--purge")
	}
	proc, err := elevated(tmpExe, args...)
	if err != nil {
		os.RemoveAll(tmp)
		if errors.Is(err, errCancelled) {
			return nil
		}
		fail(textUninstallFailed, err)
		return err
	}
	windows.CloseHandle(proc)
	// The tray icon at login and the Start menu entry are this person's:
	// with someone else's password typed at the prompt, the administrator
	// part runs as that someone and reaches only theirs.
	removeUserItems()
	return nil
}

// Remove is the administrator part of uninstalling, run from a copy of
// hako.exe outside Program Files once the uninstaller has ended. With
// purge it removes hako's data too, never the library.
func Remove(waitPID int, purge bool, dataDir string) error {
	waitExit(waitPID, 30*time.Second)
	self, _ := os.Executable()
	defer func() {
		deleteOnReboot(self)
		deleteOnReboot(filepath.Dir(self))
	}()
	dir, err := installDir()
	if err != nil {
		fail(textUninstallFailed, err)
		return err
	}
	names := []string{textStepRemoveService, textStepRemoveItems, textStepRemoveFiles}
	if purge {
		names = append(names, textStepRemoveData)
	}
	var kept string
	var onReboot bool
	err = steps(textUninstalling, names, func(next func()) error {
		if err := winsvc.Remove(); err != nil {
			return err
		}
		next()
		winsvc.RemoveFirewallRule()
		for _, pid := range processesIn(dir) {
			_ = kill(pid)
		}
		removeUserItems()
		if err := deleteKey(); err != nil {
			return err
		}
		next()
		var err error
		for range 10 { // files a killed process held can take a moment to free
			if err = os.RemoveAll(dir); err == nil {
				break
			}
			time.Sleep(500 * time.Millisecond)
		}
		if err != nil {
			// Still open in a process this one may not end, such as
			// another account's tray icon: gone at the next restart. The
			// service and the Apps entry are gone already.
			deleteTreeOnReboot(dir)
			onReboot = true
		}
		if !purge {
			return nil
		}
		next()
		if reason := unsafeToPurge(dataDir); reason != "" {
			kept = reason
			return nil
		}
		return os.RemoveAll(dataDir)
	})
	if err != nil {
		fail(textUninstallFailed, err)
		return err
	}
	icon, body := uintptr(iconHako), textDataRemoved
	switch {
	case !purge:
		body = fmt.Sprintf(textDataKept, dataDir)
	case kept != "":
		icon, body = iconWarning, kept
	}
	if onReboot {
		body += "\n\n" + fmt.Sprintf(textFilesOnReboot, dir)
	}
	tell(icon, textUninstalled, body)
	return nil
}

// unsafeToPurge says why dataDir is not removed whole, "" when it can be:
// it must be hako's own data folder, and the library must not be in it.
func unsafeToPurge(dataDir string) string {
	if !filepath.IsAbs(dataDir) || filepath.Dir(dataDir) == dataDir {
		return fmt.Sprintf(textPurgeSkipped, dataDir)
	}
	dbPath := filepath.Join(dataDir, "hako.db")
	if _, err := os.Stat(dbPath); err != nil {
		// No database yet, in a folder of hako's name: nothing in it to
		// spare. Any other failure leaves unknown where the library is.
		if errors.Is(err, os.ErrNotExist) && strings.EqualFold(filepath.Base(dataDir), "hako") {
			return ""
		}
		return fmt.Sprintf(textPurgeSkipped, dataDir)
	}
	conn, err := db.Open(dbPath)
	if err != nil {
		return fmt.Sprintf(textPurgeSkipped, dataDir)
	}
	defer conn.Close()
	var root string
	err = conn.QueryRowContext(context.Background(), `SELECT value FROM settings WHERE key = 'library_root'`).Scan(&root)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Sprintf(textPurgeSkipped, dataDir)
	}
	if root != "" {
		if rel, err := filepath.Rel(dataDir, root); err == nil && !strings.HasPrefix(rel, "..") {
			return fmt.Sprintf(textPurgeLibrary, dataDir)
		}
	}
	return ""
}

// NoteVersion keeps the Installed apps entry's version and size current
// after hako updates itself; the service calls it as it starts.
func NoteVersion(version string) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	key, err := openKey()
	if err != nil {
		return // installed some other way
	}
	defer key.Close()
	_ = noteVersion(key, filepath.Dir(exe), version)
}

// fromArgs reads the service's settings out of its command line.
func fromArgs(args []string, cfg config.Config) config.Config {
	for i := 0; i+1 < len(args); i++ {
		switch args[i] {
		case "--data":
			cfg.DataDir = args[i+1]
		case "--addr":
			cfg.Addr = args[i+1]
		case "--https-addr":
			cfg.HTTPSAddr = args[i+1]
		}
	}
	return cfg
}

// portOf is the port in a listen address such as ":8080".
func portOf(addr string) int {
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		return 8080
	}
	n, err := strconv.Atoi(p)
	if err != nil {
		return 8080
	}
	return n
}

func orUnknown(v string) string {
	if v == "" {
		return textUnknownVersion
	}
	return v
}
