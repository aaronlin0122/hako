package lockdown

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// private gives the service and administrators full control, inherited by
// everything below, and no one else anything.
const private = "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"

// Folder makes dir private once: its permissions stop following
// ProgramData's. Before that, what another account may have put there to
// steer the service elsewhere goes, as removed lists: every link (hako
// makes none there), and a second name another account gave a file. A
// folder already private is left as it is, so this costs nothing at later
// starts.
//
// Nothing here follows a link: the service runs as SYSTEM, and changing
// what a link points at would change a file outside the folder.
func Folder(dir string) (removed []string, err error) {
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

	var errs []error
	walkErr := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return nil
		}
		// A link or junction is not walked into, only taken away: removing
		// it removes the link, never what it points at.
		if d.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			if err := os.Remove(path); err != nil {
				errs = append(errs, err)
			} else {
				removed = append(removed, path)
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		// A file of another account's with a second name elsewhere would
		// take the folder's permissions to that other name too.
		if ok, err := Trusted(path); err != nil || ok {
			return nil
		}
		if n, err := names(path); err == nil && n > 1 {
			if err := os.Remove(path); err != nil {
				errs = append(errs, err)
			} else {
				removed = append(removed, path)
			}
		}
		return nil
	})
	if walkErr != nil {
		errs = append(errs, walkErr)
	}

	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return removed, errors.Join(append(errs, err)...)
	}
	want, err := windows.SecurityDescriptorFromString(private)
	if err != nil {
		return removed, errors.Join(append(errs, err)...)
	}
	dacl, _, err := want.DACL()
	if err != nil {
		return removed, errors.Join(append(errs, err)...)
	}
	// Setting it carries the inherited part down to everything below.
	if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		admins, nil, dacl, nil); err != nil {
		errs = append(errs, err)
	}
	return removed, errors.Join(errs...)
}

// Trusted reports whether path is owned by the service or the
// administrators, as everything hako and an elevated hako command write is.
// A link is not: it is not followed, and hako makes none there.
func Trusted(path string) (bool, error) {
	h, err := open(path, windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return false, err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return false, nil
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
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

// names is how many names (hard links) the file at path has.
func names(path string) (uint32, error) {
	h, err := open(path, windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return 0, err
	}
	return info.NumberOfLinks, nil
}

// open opens path itself for access, a link included rather than followed.
func open(path string, access uint32) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateFile(p, access,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return 0, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	return h, nil
}
