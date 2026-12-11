// Package atomicfile writes files so a reader sees the old content or the
// new, never part of it, even when two writers race.
package atomicfile

import (
	"os"
	"path/filepath"
	"time"
)

// Write writes data to path through a temporary file of its own in the same
// folder, made first if missing, and renames it into place.
func Write(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// On Windows a file someone is reading cannot be replaced; a poster or
	// subtitle is read in moments, so try again for a little while.
	for range renameTries - 1 {
		if err := os.Rename(tmp.Name(), path); err == nil {
			return nil
		}
		time.Sleep(renameWait)
	}
	return os.Rename(tmp.Name(), path)
}

const (
	renameTries = 10
	renameWait  = 50 * time.Millisecond
)
