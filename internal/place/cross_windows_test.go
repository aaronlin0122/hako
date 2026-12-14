package place

import "golang.org/x/sys/windows"

// crossDevice is the error a move to another volume gives.
var crossDevice error = windows.ERROR_NOT_SAME_DEVICE
