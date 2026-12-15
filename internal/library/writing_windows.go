package library

import (
	"errors"

	"golang.org/x/sys/windows"

	"github.com/aaronlin0122/hako/internal/winpath"
)

// beingWritten reports whether another program has the file at path open
// for writing: opening it while allowing no one to write fails then.
func beingWritten(path string) bool {
	p, err := windows.UTF16PtrFromString(winpath.Extended(path))
	if err != nil {
		return false
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return errors.Is(err, windows.ERROR_SHARING_VIOLATION)
	}
	windows.CloseHandle(h)
	return false
}
