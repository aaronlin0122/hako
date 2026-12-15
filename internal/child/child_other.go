//go:build !windows

package child

import "os/exec"

// Start starts cmd; only on Windows does hako hold it to its memory.
func Start(cmd *exec.Cmd, _ uint64) error { return cmd.Start() }
