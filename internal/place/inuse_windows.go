package place

import (
	"errors"

	"golang.org/x/sys/windows"
)

// inUse: Windows refuses to move or delete a file another program has open,
// and a folder holding one.
func inUse(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED) ||
		errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}
