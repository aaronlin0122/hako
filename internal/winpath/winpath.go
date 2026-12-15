// Package winpath writes paths for Windows calls that, unlike Go's os
// package, do not reach past MAX_PATH by themselves.
package winpath

import "strings"

// longFrom is where Windows stops taking a plain path: MAX_PATH less room
// for a file name in a folder, as Go's os package counts it.
const longFrom = 248

// Extended returns an absolute path that is too long for a plain Windows
// call in the \\?\ form, which has no such limit; any other path as it is.
// The \\?\ form is taken literally, so a path with . or .. in it, or a
// relative one, is left for the call to refuse.
func Extended(path string) string {
	if len(path) < longFrom || strings.HasPrefix(path, `\\?\`) || strings.HasPrefix(path, `\\.\`) {
		return path
	}
	p := strings.ReplaceAll(path, "/", `\`)
	for _, part := range strings.Split(p, `\`) {
		if part == "." || part == ".." {
			return path
		}
	}
	switch {
	case strings.HasPrefix(p, `\\`): // \\server\share\...
		return `\\?\UNC\` + p[2:]
	case len(p) >= 3 && p[1] == ':' && p[2] == '\\' && isLetter(p[0]):
		return `\\?\` + p
	}
	return path
}

func isLetter(c byte) bool { return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' }
