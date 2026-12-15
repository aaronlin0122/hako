package lockdown

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The folder gives the service and administrators full control, inherited
// by everything below, and no one else anything. What is below it gets the
// same as inherited, set item by item: the system's own spreading of a
// folder's permissions is not used, as nothing says it stops at a link.
const (
	folderSD = "O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	dirSD    = "O:BAD:AI(A;OICIID;FA;;;SY)(A;OICIID;FA;;;BA)"
	fileSD   = "O:BAD:AI(A;ID;FA;;;SY)(A;ID;FA;;;BA)"
	newSD    = "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
)

// done is written in the folder once everything in it has been put right,
// so a start that could not finish tries again.
const done = ".private"

var errLink = errors.New("the folder is a link; left as it is")

// Folder makes dir private, once. A new folder is made private from the
// start. One that is there already is closed to other accounts first, so
// nothing can be added while it is gone through; then what another account
// may have put there to steer the service elsewhere goes, as removed lists
// (every link, as hako makes none there, and a second name another
// account gave a file), and everything else becomes the administrators'
// with the folder's permissions. A folder that is itself a link is left
// alone, as are hako's own files that have a second name elsewhere.
//
// Nothing here follows a link: the service runs as SYSTEM, and changing
// what a link points at would change something outside the folder.
func Folder(dir string) (removed []string, err error) {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return nil, err
	}
	if err := create(dir); err == nil {
		return nil, mark(dir)
	} else if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil, &fs.PathError{Op: "mkdir", Path: dir, Err: err}
	}

	h, err := open(dir, windows.READ_CONTROL|windows.WRITE_DAC|windows.WRITE_OWNER|windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h)
	info, err := attributes(h)
	if err != nil {
		return nil, err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return nil, errLink
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return nil, &fs.PathError{Op: "lockdown", Path: dir, Err: errors.New("not a folder")}
	}
	if ok, err := private(h); err == nil && ok && marked(dir) {
		return nil, nil
	}

	if err := set(h, folderSD); err != nil {
		return nil, &fs.PathError{Op: "lockdown", Path: dir, Err: err}
	}
	if ok, err := private(h); err != nil || !ok {
		return nil, &fs.PathError{Op: "lockdown", Path: dir, Err: errors.Join(errors.New("permissions did not take"), err)}
	}

	var errs []error
	walkErr := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		if path == dir {
			return nil
		}
		gone, isDir, err := clear(path)
		if err != nil {
			errs = append(errs, err)
		}
		if gone {
			removed = append(removed, path)
		}
		// Only into a folder that is one, and now closed to others.
		if d.IsDir() && (gone || !isDir || err != nil) {
			return fs.SkipDir
		}
		return nil
	})
	if walkErr != nil {
		errs = append(errs, walkErr)
	}
	if len(errs) > 0 {
		return removed, errors.Join(errs...)
	}
	return removed, mark(dir)
}

// clear puts one item below the folder right. It is opened as itself, never
// through a link, and judged and changed through that one handle, so
// another name swapped in meanwhile is not what is changed. A folder is set
// before the walk goes into it, which closes it to other accounts first.
func clear(path string) (gone, isDir bool, err error) {
	h, err := open(path, windows.READ_CONTROL|windows.WRITE_DAC|windows.WRITE_OWNER|windows.FILE_READ_ATTRIBUTES|windows.DELETE)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	defer windows.CloseHandle(h)
	info, err := attributes(h)
	if err != nil {
		return false, false, &fs.PathError{Op: "lockdown", Path: path, Err: err}
	}
	isDir = info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		// Deleting the link itself, never what it points at.
		err := remove(h, path)
		return err == nil, isDir, err
	}
	if !isDir && info.NumberOfLinks > 1 {
		ok, err := ownedByUs(h)
		if err != nil {
			return false, false, &fs.PathError{Op: "lockdown", Path: path, Err: err}
		}
		if !ok {
			err := remove(h, path)
			return err == nil, false, err
		}
		// One of hako's own with another name elsewhere (a library inside
		// the folder, say): its permissions are the other name's too, so
		// they are left as they are.
		return false, false, nil
	}
	sd := fileSD
	if isDir {
		sd = dirSD
	}
	if err := set(h, sd); err != nil {
		return false, isDir, &fs.PathError{Op: "lockdown", Path: path, Err: err}
	}
	return false, isDir, nil
}

// remove deletes the name h was opened by.
func remove(h windows.Handle, path string) error {
	del := byte(1)
	if err := windows.SetFileInformationByHandle(h, windows.FileDispositionInfo, &del, 1); err != nil {
		return &fs.PathError{Op: "remove", Path: path, Err: err}
	}
	return nil
}

// set gives the item at h the owner and permissions in sddl, for it alone:
// nothing below it changes.
func set(h windows.Handle, sddl string) error {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	info := windows.SECURITY_INFORMATION(windows.OWNER_SECURITY_INFORMATION | windows.DACL_SECURITY_INFORMATION)
	if sddl == folderSD {
		if err := windows.SetKernelObjectSecurity(h, info|windows.PROTECTED_DACL_SECURITY_INFORMATION, sd); err == nil {
			return nil
		}
	}
	return windows.SetKernelObjectSecurity(h, info, sd)
}

// private reports whether the folder at h is the administrators' or the
// service's, ignores the permissions above it and lets no one else in.
func private(h windows.Handle) (bool, error) {
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return false, err
	}
	owner, _, err := sd.Owner()
	if err != nil || !trusted(owner) {
		return false, err
	}
	control, _, err := sd.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		return false, err
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil { // no list at all lets everyone in
		return false, err
	}
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return false, err
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return false, nil
		}
		if !trusted((*windows.SID)(unsafe.Pointer(&ace.SidStart))) {
			return false, nil
		}
	}
	return true, nil
}

// create makes dir private from the start; it fails if dir is there.
func create(dir string) error {
	sd, err := windows.SecurityDescriptorFromString(newSD)
	if err != nil {
		return err
	}
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	return windows.CreateDirectory(p, &sa)
}

func mark(dir string) error {
	f, err := os.OpenFile(filepath.Join(dir, done), os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}

func marked(dir string) bool {
	ok, err := Trusted(filepath.Join(dir, done))
	return err == nil && ok
}

// Trusted reports whether path is owned by the service or the
// administrators, as everything hako and an elevated hako command write is,
// and has no other name. A link is not trusted: it is not followed, and
// hako makes none there.
func Trusted(path string) (bool, error) {
	h, err := open(path, windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(h)
	info, err := attributes(h)
	if err != nil {
		return false, err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || info.NumberOfLinks > 1 {
		return false, nil
	}
	return ownedByUs(h)
}

func ownedByUs(h windows.Handle) (bool, error) {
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

func trusted(sid *windows.SID) bool {
	return sid != nil && (sid.IsWellKnown(windows.WinLocalSystemSid) || sid.IsWellKnown(windows.WinBuiltinAdministratorsSid))
}

func attributes(h windows.Handle) (windows.ByHandleFileInformation, error) {
	var info windows.ByHandleFileInformation
	err := windows.GetFileInformationByHandle(h, &info)
	return info, err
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
