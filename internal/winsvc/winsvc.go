// Package winsvc runs hako as a Windows service, registers or removes it,
// and restarts it after an update.
// On other systems every operation returns errors.ErrUnsupported.
package winsvc

// Name is the Windows service name.
const Name = "hako"
