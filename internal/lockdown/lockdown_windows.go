package lockdown

import (
	"errors"
	"io/fs"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// private gives the service and administrators full control, inherited by
// everything below, and no one else anything.
const private = "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"

// Folder makes dir private once: its permissions stop following
// ProgramData's, and an item some other account put there is taken over by
// the administrators and its own permissions dropped, as taken lists. A
// folder already private is left as it is, so this costs nothing at later
// starts.
func Folder(dir string) (taken []string, err error) {
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return nil, err
	}
	control, _, err := sd.Control()
	if err != nil {
		return nil, err
	}
	if owner, _, err := sd.Owner(); err == nil && trusted(owner) && control&windows.SE_DACL_PROTECTED != 0 {
		return nil, nil
	}

	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return nil, err
	}
	want, err := windows.SecurityDescriptorFromString(private)
	if err != nil {
		return nil, err
	}
	dacl, _, err := want.DACL()
	if err != nil {
		return nil, err
	}
	// Setting it carries the inherited part down to everything below.
	if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		admins, nil, dacl, nil); err != nil {
		return nil, err
	}

	// An item's owner may change its permissions, and permissions set on
	// the item itself stay: an item someone else owns keeps only what it
	// inherits. An empty list, not none: no list would let everyone in.
	none, err := windows.SecurityDescriptorFromString("D:")
	if err != nil {
		return nil, err
	}
	empty, _, err := none.DACL()
	if err != nil {
		return nil, err
	}
	var errs []error
	walkErr := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return nil
		}
		ok, err := Trusted(path)
		if err != nil || ok {
			return nil
		}
		if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
			windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.UNPROTECTED_DACL_SECURITY_INFORMATION,
			admins, nil, empty, nil); err != nil {
			errs = append(errs, &fs.PathError{Op: "take over", Path: path, Err: err})
			return nil
		}
		taken = append(taken, path)
		return nil
	})
	return taken, errors.Join(append(errs, walkErr)...)
}

// Trusted reports whether path is owned by the service or the
// administrators, as everything hako and an elevated hako command write is.
func Trusted(path string) (bool, error) {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false, err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return false, err
	}
	return trusted(owner), nil
}

func trusted(owner *windows.SID) bool {
	return owner != nil && (owner.IsWellKnown(windows.WinLocalSystemSid) || owner.IsWellKnown(windows.WinBuiltinAdministratorsSid))
}
