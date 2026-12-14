package library

import (
	"io/fs"
	"strings"
)

// Clutter reports whether an entry is not something a person put there to
// keep: a dot name, one Explorer hides (info may be nil when unknown), or
// the folder settings and thumbnails Explorer leaves behind.
func Clutter(name string, info fs.FileInfo) bool {
	return strings.HasPrefix(name, ".") || strings.EqualFold(name, "desktop.ini") ||
		strings.EqualFold(name, "thumbs.db") || (info != nil && hidden(info))
}
