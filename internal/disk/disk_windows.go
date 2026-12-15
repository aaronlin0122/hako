//go:build windows

package disk

import (
	"encoding/binary"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
)

func free(path string) (uint64, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var avail, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(p, &avail, &total, &totalFree); err != nil {
		return 0, err
	}
	return avail, nil
}

func fixed(root string) bool {
	p, err := windows.UTF16PtrFromString(root)
	return err == nil && windows.GetDriveType(p) == windows.DRIVE_FIXED
}

func label(root string) string {
	p, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return ""
	}
	name := make([]uint16, windows.MAX_PATH+1)
	if err := windows.GetVolumeInformation(p, &name[0], uint32(len(name)), nil, nil, nil, nil, 0); err != nil {
		return ""
	}
	return windows.UTF16ToString(name)
}

// links reports what the file system of the volume holding path supports.
func links(path string) (hard, symbolic bool, err error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false, false, err
	}
	root := make([]uint16, windows.MAX_PATH+1)
	if err := windows.GetVolumePathName(p, &root[0], uint32(len(root))); err != nil {
		return false, false, err
	}
	var flags uint32
	if err := windows.GetVolumeInformation(&root[0], nil, 0, nil, nil, &flags, nil, 0); err != nil {
		return false, false, err
	}
	return flags&windows.FILE_SUPPORTS_HARD_LINKS != 0, flags&windows.FILE_SUPPORTS_REPARSE_POINTS != 0, nil
}

// volumeID is the volume's GUID path, so a drive mounted in a folder counts
// as its own volume.
func volumeID(path string) (string, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	mount := make([]uint16, windows.MAX_PATH+1)
	if err := windows.GetVolumePathName(p, &mount[0], uint32(len(mount))); err != nil {
		return "", err
	}
	name := make([]uint16, 50)
	if err := windows.GetVolumeNameForVolumeMountPoint(&mount[0], &name[0], uint32(len(name))); err != nil {
		return "", err
	}
	return windows.UTF16ToString(name), nil
}

// ioctlVolumeGetVolumeDiskExtents asks a volume which disks it lies on.
const ioctlVolumeGetVolumeDiskExtents = 0x00560000

// disks lists the physical disk numbers the volume holding path lies on
// (more than one for a spanned volume).
func disks(path string) ([]string, error) {
	id, err := volumeID(path) // \\?\Volume{...}\
	if err != nil {
		return nil, err
	}
	p, err := windows.UTF16PtrFromString(strings.TrimSuffix(id, `\`))
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return []string{id}, nil // not a disk volume (a network drive): compare volumes
	}
	defer windows.CloseHandle(h)
	// VOLUME_DISK_EXTENTS: a count, padded to 8, then 24-byte extents
	// whose first field is the disk number.
	buf := make([]byte, 8+24*16)
	var n uint32
	if err := windows.DeviceIoControl(h, ioctlVolumeGetVolumeDiskExtents, nil, 0, &buf[0], uint32(len(buf)), &n, nil); err != nil {
		return []string{id}, nil
	}
	count := int(binary.LittleEndian.Uint32(buf))
	var out []string
	for i := 0; i < count && 8+24*(i+1) <= int(n); i++ {
		out = append(out, "disk"+strconv.FormatUint(uint64(binary.LittleEndian.Uint32(buf[8+24*i:])), 10))
	}
	if len(out) == 0 {
		return []string{id}, nil
	}
	return out, nil
}
