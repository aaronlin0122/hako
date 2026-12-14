//go:build !windows

package place

import "syscall"

// crossDevice is the error a move to another volume gives.
var crossDevice error = syscall.EXDEV
