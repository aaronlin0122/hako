package place

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"

	"github.com/aaronlin0122/hako/internal/winpath"
)

// inUse: Windows refuses to move or delete a file another program has open,
// and a folder holding one. A folder's refusal reads like a lack of
// permission, so the message names both.
func inUse(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED) ||
		errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}

// otherVolume: a move to another drive, which only a copy can do.
func otherVolume(err error) bool { return errors.Is(err, windows.ERROR_NOT_SAME_DEVICE) }

// openSource opens a file to copy, refused (ERROR_SHARING_VIOLATION, so
// ErrInUse) while a program has it open to write: a copy into the inbox
// still going on would be copied cut short.
func openSource(path string) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(winpath.Extended(path))
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}
