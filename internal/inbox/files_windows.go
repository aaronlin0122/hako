//go:build windows

package inbox

import (
	"errors"
	"io/fs"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"github.com/aaronlin0122/hako/internal/winpath"
)

// latest is the later of when fi was written and when it was made here.
func latest(fi fs.FileInfo) time.Time {
	t := fi.ModTime()
	if a, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		if made := time.Unix(0, a.CreationTime.Nanoseconds()); made.After(t) {
			return made
		}
	}
	return t
}

// writing reports whether a program has path open to write, as a copy
// going on does: opening it while letting others only read is refused.
// Others may still rename or delete it while it is open here.
func writing(path string) bool {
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
