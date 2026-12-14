//go:build !windows

package media

import "os/exec"

func hideWindow(*exec.Cmd) {}

// startChild starts cmd.
func startChild(cmd *exec.Cmd) error { return cmd.Start() }
