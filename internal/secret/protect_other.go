//go:build !windows

package secret

// protect keeps the key as it is outside Windows, where hako runs only for
// development; the file's permissions are what protect it.
func protect(data []byte) ([]byte, error) { return data, nil }

func unprotect(data []byte) ([]byte, error) { return data, nil }
