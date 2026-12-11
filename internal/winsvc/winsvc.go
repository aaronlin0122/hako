// Package winsvc runs hako as a Windows service and installs or removes it,
// and restarts hako, as the service or in a console, after an update.
// On other systems every operation returns errors.ErrUnsupported.
package winsvc

// Name is the Windows service name.
const Name = "hako"
