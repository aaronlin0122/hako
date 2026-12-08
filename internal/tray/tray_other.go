//go:build !windows

package tray

import "errors"

// Run is only supported on Windows.
func Run(string) error { return errors.ErrUnsupported }
