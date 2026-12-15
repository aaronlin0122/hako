//go:build !windows

package lockdown

// Folder does nothing here: hako runs as a service only on Windows, and
// elsewhere the folder belongs to whoever runs it.
func Folder(string) (removed []string, err error) { return nil, nil }

// Trusted reports whether path was written by the service or an
// administrator; here every file is.
func Trusted(string) (bool, error) { return true, nil }
