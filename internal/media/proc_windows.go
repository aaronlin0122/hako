package media

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps ffmpeg from flashing a console window when hako runs
// from the tray or as a service.
func hideWindow(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
