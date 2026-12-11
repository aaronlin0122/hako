//go:build !windows

package library

import "io/fs"

// hidden reports whether a file manager hides the entry; elsewhere a leading
// dot, which Browse already skips, is all there is.
func hidden(fs.FileInfo) bool { return false }
