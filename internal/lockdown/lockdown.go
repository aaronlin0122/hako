// Package lockdown keeps hako's data folder to the service and the
// computer's administrators. On Windows the folder under ProgramData would
// otherwise let every account on the computer read the database and the
// keys, and add files the service later trusts.
package lockdown

import "errors"

// ErrForeign is a folder that another account made and keeps: hako does
// not use it.
var ErrForeign = errors.New("the folder belongs to another account")
