// Package disk answers questions about the volumes paths live on.
package disk

// Free returns the bytes available to hako on the volume containing path.
func Free(path string) (uint64, error) { return free(path) }

// Label returns the name a person gave the volume at root, such as 資料,
// or "" if it has none or the system keeps none.
func Label(root string) string { return label(root) }

// SameVolume reports whether a and b, which must exist, are on the same
// volume, so a hard link or a rename between them works.
func SameVolume(a, b string) (bool, error) {
	va, err := volumeID(a)
	if err != nil {
		return false, err
	}
	vb, err := volumeID(b)
	if err != nil {
		return false, err
	}
	return va == vb, nil
}

// SameDisk reports whether a and b, which must exist, are on the same
// physical disk, so a broken disk would take both. Where the system does not
// say, it falls back to whether they are on the same volume.
func SameDisk(a, b string) (bool, error) {
	da, err := disks(a)
	if err != nil {
		return false, err
	}
	db, err := disks(b)
	if err != nil {
		return false, err
	}
	for _, x := range da {
		for _, y := range db {
			if x == y {
				return true, nil
			}
		}
	}
	return false, nil
}
