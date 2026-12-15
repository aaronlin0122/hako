//go:build !windows

package app

import (
	"errors"
	"io"
	"os"
	"syscall"
)

// holdDataDir locks path for as long as hako runs: a second hako on the
// same data folder cannot.
func holdDataDir(path string) (io.Closer, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errDataDirInUse
		}
		return nil, err
	}
	return f, nil
}
