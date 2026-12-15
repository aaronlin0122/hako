package app

import (
	"errors"
	"io"

	"golang.org/x/sys/windows"
)

// holdDataDir opens path shared with no one, for as long as hako runs: a
// second hako on the same data folder cannot.
func holdDataDir(path string) (io.Closer, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		return nil, errDataDirInUse
	}
	if err != nil {
		return nil, err
	}
	return handle(h), nil
}

type handle windows.Handle

func (h handle) Close() error { return windows.CloseHandle(windows.Handle(h)) }
