//go:build !windows

package setup

import (
	"errors"

	"github.com/aaronlin0122/hako/internal/config"
)

// Launch is only supported on Windows.
func Launch(string, config.Config) error { return errors.ErrUnsupported }

// Install is only supported on Windows.
func Install(string, config.Config) error { return errors.ErrUnsupported }

// Uninstall is only supported on Windows.
func Uninstall(config.Config) error { return errors.ErrUnsupported }

// Remove is only supported on Windows.
func Remove(int, bool, string) error { return errors.ErrUnsupported }

// NoteVersion does nothing outside Windows.
func NoteVersion(string) {}

// KeepShortcut does nothing outside Windows.
func KeepShortcut() {}

// Answers is only supported on Windows.
func Answers(string) bool { return false }
