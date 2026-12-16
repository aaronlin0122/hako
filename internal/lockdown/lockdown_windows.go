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

// Folder makes dir private, once. A new folder is made private from the
// start. One that is there already is closed to other accounts first, so
// nothing can be added while it is gone through; then what another account
// may have put there to steer the service elsewhere goes, as removed lists
// (its links, and a second name it gave a file), and everything else
// becomes the administrators' with the folder's permissions. A link the
// administrators made, there or in place of the folder, is theirs to keep
// and is left as it is, as are hako's own files with a second name
// elsewhere. A folder neither the service nor the administrators own is
// another account's: ErrForeign, and it must not be used.
//
// Nothing here follows a link: the service runs as SYSTEM, and changing
// what a link points at would change something outside the folder. Each
// item is opened from the folder it was listed in, as itself, and judged
// and changed through that one handle.
func Folder(dir string) (removed []string, err error) {
	// A share's computer keeps its own accounts and permissions.
	if root, err := windows.UTF16PtrFromString(filepath.VolumeName(dir) + `\`); err == nil &&
		windows.GetDriveType(root) == windows.DRIVE_REMOTE {
		return nil, nil
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return nil, err
	}
	if err := create(dir); err == nil {
		return nil, mark(dir)
	} else if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil, &fs.PathError{Op: "mkdir", Path: dir, Err: err}
	}

	h, err := open(dir, itemAccess|windows.FILE_LIST_DIRECTORY)
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return nil, ErrForeign // hako's own lets the service in
	}
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h)
	var flags uint32
	if err := windows.GetVolumeInformationByHandle(h, nil, 0, nil, nil, &flags, nil, 0); err != nil {
		return nil, err
	}
	if flags&windows.FILE_PERSISTENT_ACLS == 0 {
		return nil, nil // a drive without permissions (FAT32, exFAT): nothing to keep anyone out
	}
	info, err := attributes(h)
	if err != nil {
		return nil, err
	}
	// Only one hako or an administrator made is used, and taken over: the
	// owner's own account counts when it is an administrator's.
	if ok, err := ownedByUs(h); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrForeign
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return nil, nil
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return nil, &fs.PathError{Op: "lockdown", Path: dir, Err: errors.New("not a folder")}
	}
	if ok, err := private(h); err == nil && ok && marked(dir) {
		return nil, nil
	}

	defer privileged()()
	if err := set(h, folderSD); err != nil {
		return nil, &fs.PathError{Op: "lockdown", Path: dir, Err: err}
	}
	if ok, err := private(h); err != nil || !ok {
		return nil, &fs.PathError{Op: "lockdown", Path: dir, Err: errors.Join(errors.New("permissions did not take"), err)}
	}

	var errs []error
	sweep(h, dir, &removed, &errs)
	if len(errs) > 0 {
		return removed, errors.Join(errs...)
	}
	return removed, mark(dir)
}

// itemAccess is what an item is opened for: to judge it and set it. What
// more a folder to go into or an item to delete needs is asked for only
// then (again), as each is one more way for a program that has the file
// open to refuse.
const itemAccess = windows.READ_CONTROL | windows.WRITE_DAC | windows.WRITE_OWNER |
	windows.FILE_READ_ATTRIBUTES | windows.SYNCHRONIZE

// sweep puts right everything in the folder at dir, whose path is path, and
// in the folders below it. A folder is set before it is listed, which closes
// it to other accounts first.
func sweep(dir windows.Handle, path string, removed *[]string, errs *[]error) {
	names, err := list(dir, path)
	if err != nil {
		*errs = append(*errs, err)
		return
	}
	for _, name := range names {
		child := filepath.Join(path, name)
		gone, err := clear(dir, name, child, removed, errs)
		if err != nil {
			*errs = append(*errs, err)
		}
		if gone {
			*removed = append(*removed, child)
		}
	}
}

// clear puts right the item named name in the folder at dir, and what is
// in it, and reports whether it went.
func clear(dir windows.Handle, name, path string, removed *[]string, errs *[]error) (gone bool, err error) {
	h, err := openAt(dir, name, itemAccess)
	if errors.Is(err, windows.STATUS_OBJECT_NAME_NOT_FOUND) {
		return false, nil
	}
	if err != nil {
		return false, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	defer windows.CloseHandle(h)
	info, err := attributes(h)
	if err != nil {
		return false, &fs.PathError{Op: "lockdown", Path: path, Err: err}
	}
	isDir := info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0
	link := info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
	if link || (!isDir && info.NumberOfLinks > 1) {
		ok, err := ownedByUs(h)
		if err != nil {
			return false, &fs.PathError{Op: "lockdown", Path: path, Err: err}
		}
		if ok {
			// The administrators' link, or one of hako's own files with
			// another name elsewhere (a library inside the folder, say):
			// its permissions are that other name's too. Left as it is.
			return false, nil
		}
		// Deleting the link or the name itself, never what it points at.
		d, err := again(dir, name, windows.DELETE, info)
		if err != nil {
			return false, &fs.PathError{Op: "remove", Path: path, Err: err}
		}
		defer windows.CloseHandle(d)
		if err := remove(d, path); err != nil {
			return false, err
		}
		return true, nil
	}
	sd := fileSD
	if isDir {
		sd = dirSD
	}
	if err := set(h, sd); err != nil {
		return false, &fs.PathError{Op: "lockdown", Path: path, Err: err}
	}
	if isDir {
		l, err := again(dir, name, windows.FILE_LIST_DIRECTORY, info)
		if err != nil {
			return false, &fs.PathError{Op: "readdir", Path: path, Err: err}
		}
		defer windows.CloseHandle(l)
		sweep(l, path, removed, errs)
	}
	return false, nil
}

// again opens the item named name in the folder at dir once more for
// access, and makes sure it is the one judged, described by info.
func again(dir windows.Handle, name string, access uint32, info windows.ByHandleFileInformation) (windows.Handle, error) {
	h, err := openAt(dir, name, access|windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE)
	if err != nil {
		return 0, err
	}
	now, err := attributes(h)
	if err == nil && (now.VolumeSerialNumber != info.VolumeSerialNumber ||
		now.FileIndexHigh != info.FileIndexHigh || now.FileIndexLow != info.FileIndexLow) {
		err = errors.New("changed while it was looked at")
	}
	if err != nil {
		windows.CloseHandle(h)
		return 0, err
	}
	return h, nil
}

// list names what is in the folder at h, read through h.
func list(h windows.Handle, path string) ([]string, error) {
	var dup windows.Handle
	self := windows.CurrentProcess()
	if err := windows.DuplicateHandle(self, h, self, &dup, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
		return nil, &fs.PathError{Op: "readdir", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(dup), path)
	defer f.Close()
	return f.Readdirnames(-1)
}

// openAt opens the item named name in the folder at dir as itself, a link
// included rather than followed.
func openAt(dir windows.Handle, name string, access uint32) (windows.Handle, error) {
	objectName, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return 0, err
	}
	oa := windows.OBJECT_ATTRIBUTES{RootDirectory: dir, ObjectName: objectName, Attributes: windows.OBJ_CASE_INSENSITIVE}
	oa.Length = uint32(unsafe.Sizeof(oa))
	var h windows.Handle
	var iosb windows.IO_STATUS_BLOCK
	err = windows.NtCreateFile(&h, access, &oa, &iosb, nil, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN,
		windows.FILE_OPEN_REPARSE_POINT|windows.FILE_OPEN_FOR_BACKUP_INTENT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if err != nil {
		return 0, err
	}
	return h, nil
}

// privileged turns on the rights to read, set and take over any file's
// permissions, which the service account holds but keeps off, so another
// account's permissions cannot keep it out; it returns what turns them off
// again.
func privileged() (restore func()) {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token); err != nil {
		return func() {}
	}
	var undo []windows.Tokenprivileges
	for _, name := range []string{"SeBackupPrivilege", "SeRestorePrivilege", "SeTakeOwnershipPrivilege"} {
		p, err := windows.UTF16PtrFromString(name)
		if err != nil {
			continue
		}
		var luid windows.LUID
		if err := windows.LookupPrivilegeValue(nil, p, &luid); err != nil {
			continue
		}
		on := windows.Tokenprivileges{PrivilegeCount: 1}
		on.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
		var was windows.Tokenprivileges
		var n uint32
		// was lists it only if this turned it on.
		if err := windows.AdjustTokenPrivileges(token, false, &on, uint32(unsafe.Sizeof(was)), &was, &n); err == nil && was.PrivilegeCount == 1 {
			undo = append(undo, was)
		}
	}
	return func() {
		for i := range undo {
			_ = windows.AdjustTokenPrivileges(token, false, &undo[i], 0, nil, nil)
		}
		token.Close()
	}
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
	return trustedOwner(owner), nil
}

func trusted(sid *windows.SID) bool {
	return sid != nil && (sid.IsWellKnown(windows.WinLocalSystemSid) || sid.IsWellKnown(windows.WinBuiltinAdministratorsSid))
}

// trustedOwner is trusted, or an account among the administrators: the
// owner's own, when they first ran hako from the desktop before it was
// installed and it made the data folder. It may own what hako takes over;
// what is private stays the service's and the administrators' alone.
func trustedOwner(sid *windows.SID) bool {
	return trusted(sid) || anAdministrator(sid)
}

var procNetLocalGroupGetMembers = windows.NewLazySystemDLL("netapi32.dll").NewProc("NetLocalGroupGetMembers")

// anAdministrator reports whether sid is a direct member of this computer's
// Administrators group, whatever its name in this language of Windows.
func anAdministrator(sid *windows.SID) bool {
	ba, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return false
	}
	group, _, _, err := ba.LookupAccount("")
	if err != nil {
		return false
	}
	name, err := windows.UTF16PtrFromString(group)
	if err != nil {
		return false
	}
	var (
		buf           *byte
		read, total   uint32
		resume        uintptr
		preferredSize = uint32(0xFFFFFFFF) // MAX_PREFERRED_LENGTH: all at once
	)
	r, _, _ := procNetLocalGroupGetMembers.Call(0, uintptr(unsafe.Pointer(name)), 0,
		uintptr(unsafe.Pointer(&buf)), uintptr(preferredSize), uintptr(unsafe.Pointer(&read)),
		uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&resume)))
	if buf != nil {
		defer windows.NetApiBufferFree(buf)
	}
	if r != 0 || buf == nil {
		return false
	}
	// LOCALGROUP_MEMBERS_INFO_0 holds just the member's SID.
	for _, member := range unsafe.Slice((**windows.SID)(unsafe.Pointer(buf)), read) {
		if member != nil && member.Equals(sid) {
			return true
		}
	}
	return false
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
