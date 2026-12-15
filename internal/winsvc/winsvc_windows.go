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
	"golang.org/x/sys/windows/svc/eventlog"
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
				reportFailure(fmt.Errorf("stopped: %w", err))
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
				// A stop that was asked for is no failure, however it went
				// (Run logs it): the service manager must not start it again.
				<-errc
				return false, 0
			}
		}
	}
}

// reportFailure writes why the service stopped to the Windows event log
// (Windows Logs > Application, source hako): a failure before hako's own
// log is open, such as a data folder another account owns, is seen
// nowhere else.
func reportFailure(err error) {
	l, lerr := eventlog.Open(Name)
	if lerr != nil {
		return
	}
	defer l.Close()
	_ = l.Error(1, "hako: "+err.Error())
}

// Install registers exe as hako's automatic-start service, run with args,
// that restarts itself after a crash or when it stops with an error; or
// points the service that is there already at exe and args.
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
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{restart, restart, restart}, uint32((24 * time.Hour).Seconds())); err != nil {
		return err
	}
	// Without this only a crash counts: a hako that stops with an error,
	// such as at a boot where its port is not free yet, would stay down.
	if err := s.SetRecoveryActionsOnNonCrashFailures(true); err != nil {
		return err
	}
	// The event log source for reportFailure, so its lines read plainly in
	// the Event Viewer. Already there after the first install; without it
	// the lines are still written.
	_ = eventlog.InstallAsEventCreate(Name, eventlog.Error|eventlog.Warning|eventlog.Info)
	return nil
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
	if err := stopAndWait(s, stopWait); err != nil {
		return err
	}
	_ = eventlog.Remove(Name)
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
	// The service manager's own restart after a crash may have come first:
	// it runs, which is what was asked.
	if err := s.Start(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return err
	}
	return nil
}

// Restart stops the service and starts it again. With rollback, ready
// then says whether the new hako came up; if not, rollback puts the
// previous hako.exe back and the service is started on that. A failure is
// also written to the event log: a restart runs detached, with no window
// to say it in.
func Restart(ready func() bool, rollback func() error) (err error) {
	defer func() {
		if err != nil {
			reportFailure(fmt.Errorf("restart: %w", err))
		}
	}()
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
	// Longer than a stop by hand: given up on, the service would finish
	// stopping later and stay stopped.
	if err := stopAndWait(s, 10*time.Minute); err != nil {
		return err
	}
	err = s.Start()
	if rollback == nil || (err == nil && ready()) {
		return err
	}
	if err == nil {
		err = errors.New("the new version did not come up")
	}
	_ = stopAndWait(s, stopWait)
	if rerr := rollback(); rerr != nil {
		return errors.Join(err, rerr)
	}
	return errors.Join(err, s.Start())
}

// stopWait is how long a stop is waited for.
const stopWait = 2 * time.Minute

func stopAndWait(s *mgr.Service, wait time.Duration) error {
	_, _ = s.Control(svc.Stop) // fails when it is not running, which is fine
	for deadline := time.Now().Add(wait); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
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

// Stopped reports whether the service is stopped; false when it cannot be
// told.
func Stopped() bool {
	m, err := mgr.Connect()
	if err != nil {
		return false
	}
	defer m.Disconnect()
	s, err := m.OpenService(Name)
	if err != nil {
		return false
	}
	defer s.Close()
	st, err := s.Query()
	return err == nil && st.State == svc.Stopped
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
	return stopAndWait(s, stopWait)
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
		return fmt.Errorf("netsh %s: %w: %s", args, err, strings.TrimSpace(oemText(out)))
	}
	return nil
}

// oemText decodes what a console program wrote in the OEM code page (950
// on a Traditional Chinese Windows), which read as UTF-8 is garbled.
func oemText(b []byte) string {
	const cpOEM = 1 // CP_OEMCP
	if len(b) == 0 {
		return ""
	}
	n, err := windows.MultiByteToWideChar(cpOEM, 0, &b[0], int32(len(b)), nil, 0)
	if err != nil || n <= 0 {
		return string(b)
	}
	w := make([]uint16, n)
	if _, err := windows.MultiByteToWideChar(cpOEM, 0, &b[0], int32(len(b)), &w[0], n); err != nil {
		return string(b)
	}
	return windows.UTF16ToString(w)
}
