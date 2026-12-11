//go:build !windows

package place

// inUse: other systems move and delete open files.
func inUse(error) bool { return false }
