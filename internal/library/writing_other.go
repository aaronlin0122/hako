//go:build !windows

package library

// beingWritten: only Windows tells whether a file is open for writing.
func beingWritten(string) bool { return false }
