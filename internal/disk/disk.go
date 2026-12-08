// Package disk reports free space on the volume that holds a path.
package disk

// Free returns the bytes available to hako on the volume containing path.
func Free(path string) (uint64, error) { return free(path) }
