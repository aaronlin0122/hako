package place

import (
	"errors"

	"golang.org/x/sys/windows"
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
