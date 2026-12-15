//go:build !windows

package place

import (
	"errors"
	"os"
	"syscall"
)

// inUse: other systems move and delete open files.
func inUse(error) bool { return false }

// otherVolume: a move to another file system, which only a copy can do.
func otherVolume(err error) bool { return errors.Is(err, syscall.EXDEV) }

// openSource opens a file to copy; only Windows tells whether a program
// is still writing it.
func openSource(path string) (*os.File, error) { return os.Open(path) }
