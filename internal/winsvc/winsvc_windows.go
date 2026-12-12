//go:build windows

package winsvc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// trayRunValue is the per-user Run entry that starts the tray icon at login.
const trayRunValue = "hako-tray"

// IsService reports whether the process was started by the service manager.
func IsService() (bool, error) { return svc.IsWindowsService() }

// Run hands control to the service manager and runs fn until the service is
// stopped, at which point fn's context is cancelled.
func Run(fn func(ctx context.Context) error) error {
	return svc.Run(Name, &handler{fn: fn})
}

type handler struct {
	fn func(ctx context.Context) error
}

func (h *handler) Execute(_ []string, reqs <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errc := make(chan error, 1)
	go func() { errc <- h.fn(ctx) }()
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}

	for {
		select {
		case err := <-errc:
			// Exiting with an error makes the service manager apply the
			// restart-on-failure actions set by Install.
			if err != nil {
				return true, 1
			}
			return false, 0
		case req := <-reqs:
			switch req.Cmd {
			case svc.Interrogate:
				status <- req.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				cancel()
				if err := <-errc; err != nil {
					return true, 1
				}
				return false, 0
			}
		}
	}
}

// Install registers hako as an automatic-start service that restarts itself
// after a crash, passing args on every start, and adds the tray icon to the
// installing user's login items with trayArgs.
func Install(args, trayArgs []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect to service manager (run as administrator): %w", err)
	}
	defer m.Disconnect()

	if s, err := m.OpenService(Name); err == nil {
		s.Close()
		return fmt.Errorf("service %q already exists; uninstall it first", Name)
	}
	s, err := m.CreateService(Name, exe, mgr.Config{
		DisplayName:      "hako",
		Description:      "hako 本地資源網站",
		StartType:        mgr.StartAutomatic,
		DelayedAutoStart: true,
	}, args...)
	if err != nil {
		return err
	}
	defer s.Close()
	restart := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 5 * time.Second}
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{restart, restart, restart}, uint32((24 * time.Hour).Seconds())); err != nil {
		return err
	}
	if err := allowThroughFirewall(exe); err != nil {
		return err
	}

	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue(trayRunValue, windows.ComposeCommandLine(append([]string{exe}, trayArgs...)))
}

// Uninstall stops and removes the service and the tray login item.
func Uninstall() error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect to service manager (run as administrator): %w", err)
	}
	defer m.Disconnect()
	s, err := m.OpenService(Name)
	if err != nil {
		return fmt.Errorf("service %q is not installed", Name)
	}
	defer s.Close()
	s.Control(svc.Stop) // best effort; it may already be stopped
	if err := s.Delete(); err != nil {
		return err
	}
	removeFirewallRule()

	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err == nil {
		defer key.Close()
		if err := key.DeleteValue(trayRunValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Start asks the service manager to start the service.
func Start() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(Name)
	if err != nil {
		return err
	}
	defer s.Close()
	return s.Start()
}

// Restart stops the service and starts it again. With rollback, it then
// watches the service for a while; if it stops, rollback puts the previous
// hako.exe back and the service is started on that.
func Restart(rollback func() error) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(Name)
	if err != nil {
		return err
	}
	defer s.Close()
	if err := stopAndWait(s); err != nil {
		return err
	}
	err = s.Start()
	if rollback == nil || (err == nil && staysRunning(s, 30*time.Second)) {
		return err
	}
	_ = stopAndWait(s)
	if rerr := rollback(); rerr != nil {
		return errors.Join(err, rerr)
	}
	return errors.Join(err, s.Start())
}

func stopAndWait(s *mgr.Service) error {
	_, _ = s.Control(svc.Stop) // fails when it is not running, which is fine
	for deadline := time.Now().Add(2 * time.Minute); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		st, err := s.Query()
		if err != nil {
			return err
		}
		if st.State == svc.Stopped {
			return nil
		}
	}
	return fmt.Errorf("service %q did not stop", Name)
}

// staysRunning reports whether the service does not stop within d: a hako
// that cannot start stops right away.
func staysRunning(s *mgr.Service, d time.Duration) bool {
	for deadline := time.Now().Add(d); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		if st, err := s.Query(); err != nil || st.State == svc.Stopped {
			return false
		}
	}
	return true
}

// Relaunch waits for process pid to end, then starts exe with args in a
// console window of its own. With rollback, it then watches the new process
// for a while; if it ends, rollback puts the previous hako.exe back and that
// is started instead.
func Relaunch(pid int, exe string, args []string, rollback func() error) error {
	if p, err := os.FindProcess(pid); err == nil {
		// Windows can wait for any process, not only a child.
		done := make(chan struct{})
		go func() { _, _ = p.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(2 * time.Minute):
			return fmt.Errorf("process %d did not end", pid)
		}
	}
	proc, err := startInConsole(exe, args)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(proc)
	if rollback == nil {
		return nil
	}
	if ev, err := windows.WaitForSingleObject(proc, uint32((30 * time.Second).Milliseconds())); err != nil || ev == uint32(windows.WAIT_TIMEOUT) {
		return err
	}
	if err := rollback(); err != nil {
		return err
	}
	proc, err = startInConsole(exe, args)
	if err == nil {
		windows.CloseHandle(proc)
	}
	return err
}

// startInConsole starts exe with args in a new console window and returns
// its process handle. It calls CreateProcess itself because os/exec always
// hands the child standard handles, NUL where none are given, and a
// process writing to NUL leaves its new console blank.
func startInConsole(exe string, args []string) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return 0, err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{exe}, args...)))
	if err != nil {
		return 0, err
	}
	si := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{}))}
	var pi windows.ProcessInformation
	if err := windows.CreateProcess(name, line, nil, nil, false, windows.CREATE_NEW_CONSOLE, nil, nil, &si, &pi); err != nil {
		return 0, err
	}
	windows.CloseHandle(pi.Thread)
	return pi.Process, nil
}

// Detach starts exe with args as a process of its own, which keeps running
// when the service that started it stops.
func Detach(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP,
		HideWindow:    true,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// Stop asks the service manager to stop the service.
func Stop() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(Name)
	if err != nil {
		return err
	}
	defer s.Close()
	_, err = s.Control(svc.Stop)
	return err
}

const firewallRule = "hako"

// allowThroughFirewall lets Windows Firewall pass incoming TCP connections
// to hako: the home network and Tailscale on the web port, and the internet
// on 443 once the router forwards it.
func allowThroughFirewall(exe string) error {
	removeFirewallRule()
	return netsh(`advfirewall firewall add rule name="` + firewallRule + `" dir=in action=allow protocol=TCP ` +
		`profile=any enable=yes program="` + exe + `"`)
}

// removeFirewallRule deletes the rule, if it is there.
func removeFirewallRule() {
	_ = netsh(`advfirewall firewall delete rule name="` + firewallRule + `"`)
}

func netsh(args string) error {
	path := filepath.Join(os.Getenv("SystemRoot"), "System32", "netsh.exe")
	cmd := exec.Command(path)
	// netsh wants quotes around values only, so the command line is written
	// out rather than escaped argument by argument.
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + path + `" ` + args, HideWindow: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("netsh %s: %w: %s", args, err, strings.TrimSpace(string(out)))
	}
	return nil
}
