//go:build !windows

package place

import (
	"errors"
	"syscall"
)

// inUse: other systems move and delete open files.
func inUse(error) bool { return false }

// otherVolume: a move to another file system, which only a copy can do.
func otherVolume(err error) bool { return errors.Is(err, syscall.EXDEV) }
