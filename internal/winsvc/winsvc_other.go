//go:build !windows

package winsvc

import (
	"context"
	"errors"
)

// IsService is always false outside Windows.
func IsService() (bool, error) { return false, nil }

// Run is only supported on Windows.
func Run(func(ctx context.Context) error) error { return errors.ErrUnsupported }

// Start is only supported on Windows.
func Start() error { return errors.ErrUnsupported }

// Stop is only supported on Windows.
func Stop() error { return errors.ErrUnsupported }

// Restart is only supported on Windows.
func Restart(func() bool, func() error) error { return errors.ErrUnsupported }

// Detach is only supported on Windows.
func Detach(string, ...string) error { return errors.ErrUnsupported }
