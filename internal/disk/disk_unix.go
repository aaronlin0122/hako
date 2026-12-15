//go:build !windows

package disk

import (
	"strconv"

	"golang.org/x/sys/unix"
)

func free(path string) (uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}

func label(string) string { return "" }

func fixed(string) bool { return true }

// links is true for both: the file systems hako meets here have them.
func links(string) (hard, symbolic bool, err error) { return true, true, nil }

func volumeID(path string) (string, error) {
	var st unix.Stat_t
	if err := unix.Stat(path, &st); err != nil {
		return "", err
	}
	return strconv.FormatUint(uint64(st.Dev), 10), nil
}

// disks is the volume's device on systems hako does not run on for real.
func disks(path string) ([]string, error) {
	id, err := volumeID(path)
	return []string{id}, err
}
