package child

import (
	"log/slog"
	"os/exec"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	mu   sync.Mutex
	jobs = map[uint64]windows.Handle{}
)

// job is a job object that ends every process in it when hako's last
// handle to it closes, as it does when hako exits or crashes, and with
// memory not 0 ends one that commits more than that.
func job(memory uint64) windows.Handle {
	mu.Lock()
	defer mu.Unlock()
	if j, ok := jobs[memory]; ok {
		return j
	}
	j, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		slog.Warn("job object not created", "err", err)
		return 0
	}
	var limit windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limit.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if memory != 0 {
		limit.BasicLimitInformation.LimitFlags |= windows.JOB_OBJECT_LIMIT_PROCESS_MEMORY
		limit.ProcessMemoryLimit = uintptr(memory)
	}
	if _, err := windows.SetInformationJobObject(j, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limit)), uint32(unsafe.Sizeof(limit))); err != nil {
		slog.Warn("job object not set up", "err", err)
		windows.CloseHandle(j)
		return 0
	}
	jobs[memory] = j
	return j
}

// Start starts cmd so that it ends with hako, and with memory not 0 so
// that it ends on committing more memory than that.
func Start(cmd *exec.Cmd, memory uint64) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	j := job(memory)
	if j == 0 {
		return nil
	}
	p, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(j, p)
		windows.CloseHandle(p)
	}
	if err != nil {
		slog.Warn("child process not tied to hako", "program", cmd.Path, "err", err)
	}
	return nil
}
