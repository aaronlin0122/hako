package place

import "github.com/aaronlin0122/hako/internal/apperr"

// ErrInUse means a file or folder could not be moved because something
// has it open, as a friend downloading or watching it.
var ErrInUse = apperr.New(apperr.Conflict, "file_in_use")

// InUse turns the error of a rename or remove that failed because the file
// is open into ErrInUse, and returns any other error as it is.
func InUse(err error) error {
	if err != nil && inUse(err) {
		return ErrInUse
	}
	return err
}
