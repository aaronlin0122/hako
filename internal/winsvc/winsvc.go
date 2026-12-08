// Package winsvc runs hako as a Windows service and installs or removes it.
// On other systems every operation returns errors.ErrUnsupported.
package winsvc

// Name is the Windows service name.
const Name = "hako"
