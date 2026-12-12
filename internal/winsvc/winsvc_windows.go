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

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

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

// Install registers exe as hako's automatic-start service, run with args,
// that restarts itself after a crash, or points the service there already
// at exe and args.
func Install(exe string, args []string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()

	cfg := mgr.Config{
		DisplayName:      "hako",
		Description:      "hako 本地資源網站",
		StartType:        mgr.StartAutomatic,
		DelayedAutoStart: true,
	}
	s, err := m.OpenService(Name)
	if err == nil {
		cfg.ServiceType = windows.SERVICE_WIN32_OWN_PROCESS
		cfg.ErrorControl = mgr.ErrorNormal
		cfg.BinaryPathName = windows.ComposeCommandLine(append([]string{exe}, args...))
		err = s.UpdateConfig(cfg)
	} else {
		s, err = m.CreateService(Name, exe, cfg, args...)
	}
	if err != nil {
		return err
	}
	defer s.Close()
	restart := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 5 * time.Second}
	return s.SetRecoveryActions([]mgr.RecoveryAction{restart, restart, restart}, uint32((24 * time.Hour).Seconds()))
}

// Installed returns the program and arguments the service runs, and false
// when there is no service. It needs no administrator rights.
func Installed() (exe string, args []string, ok bool, err error) {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return "", nil, false, err
	}
	defer windows.CloseServiceHandle(scm)
	name, _ := windows.UTF16PtrFromString(Name)
	h, err := windows.OpenService(scm, name, windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return "", nil, false, nil
		}
		return "", nil, false, err
	}
	s := &mgr.Service{Name: Name, Handle: h}
	defer s.Close()
	cfg, err := s.Config()
	if err != nil {
		return "", nil, false, err
	}
	line, err := windows.DecomposeCommandLine(cfg.BinaryPathName)
	if err != nil || len(line) == 0 {
		return "", nil, false, fmt.Errorf("service command line %q: %w", cfg.BinaryPathName, err)
	}
	return line[0], line[1:], true, nil
}

// Remove stops and removes the service, if there is one.
func Remove() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(Name)
	if err != nil {
		return nil // not installed
	}
	defer s.Close()
	if err := stopAndWait(s); err != nil {
		return err
	}
	return s.Delete()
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

// Stop stops the service, if there is one, and waits until it has.
func Stop() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(Name)
	if err != nil {
		return nil // not installed
	}
	defer s.Close()
	return stopAndWait(s)
}

const firewallRule = "hako"

// AllowThroughFirewall lets Windows Firewall pass incoming TCP connections
// to hako: the home network and Tailscale on the web port, and the internet
// on 443 once the router forwards it.
func AllowThroughFirewall(exe string) error {
	RemoveFirewallRule()
	return netsh(`advfirewall firewall add rule name="` + firewallRule + `" dir=in action=allow protocol=TCP ` +
		`profile=any enable=yes program="` + exe + `"`)
}

// RemoveFirewallRule deletes the rule, if it is there.
func RemoveFirewallRule() {
	_ = netsh(`advfirewall firewall delete rule name="` + firewallRule + `"`)
}

func netsh(args string) error {
	path := filepath.Join(os.Getenv("SystemRoot"), "System32", "netsh.exe")
	cmd := exec.Command(path)
	// netsh wants quotes around values only, so the command line is written
	// out rather than escaped argument by argument.
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + path + `" ` + args, HideWindow: true,
		CreationFlags: windows.CREATE_NO_WINDOW}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("netsh %s: %w: %s", args, err, strings.TrimSpace(string(out)))
	}
	return nil
}
