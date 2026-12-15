//go:build !windows

package inbox

import (
	"io/fs"
	"time"
)

// latest is when fi was written: other systems keep no time a file was
// made that a copy sets.
func latest(fi fs.FileInfo) time.Time { return fi.ModTime() }

// writing reports whether a program has path open to write; only Windows
// tells.
func writing(string) bool { return false }
