package library

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/aaronlin0122/hako/internal/apperr"
)

// Errors of browsing this computer's folders.
var (
	ErrFolderNotFound   = apperr.New(apperr.NotFound, "folder_not_found")
	ErrFolderUnreadable = apperr.New(apperr.Forbidden, "folder_unreadable")
)

// Entry is a folder or file in a listing.
type Entry struct {
	Name string
	Path string
	Dir  bool
	Size int64
}

// Listing is one folder's contents. Parent is "" at the top of a drive,
// where the next step up is the list of places.
type Listing struct {
	Path    string
	Parent  string
	Entries []Entry
}

// Drives are where browsing starts: every drive letter on Windows, the
// file system root elsewhere.
func Drives() []string {
	if runtime.GOOS != "windows" {
		return []string{"/"}
	}
	var drives []string
	for l := 'A'; l <= 'Z'; l++ {
		d := string(l) + `:\`
		if _, err := os.Stat(d); err == nil {
			drives = append(drives, d)
		}
	}
	return drives
}

// Browse lists the folders and files in dir, folders first. Hidden and
// system entries are left out.
func Browse(dir string) (*Listing, error) {
	if !filepath.IsAbs(dir) {
		return nil, ErrFolderNotFound
	}
	dir = filepath.Clean(dir)
	entries, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, ErrFolderNotFound
	case errors.Is(err, fs.ErrPermission):
		return nil, ErrFolderUnreadable
	case err != nil:
		// A file, or a drive with no disc in it.
		return nil, ErrFolderNotFound
	}
	l := &Listing{Path: dir, Entries: []Entry{}}
	if parent := filepath.Dir(dir); parent != dir {
		l.Parent = parent
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") || name == "System Volume Information" {
			continue
		}
		info, err := e.Info()
		if err != nil || hidden(info) {
			continue
		}
		// A link to a folder is a folder to the person browsing.
		isDir := info.IsDir()
		if info.Mode()&fs.ModeSymlink != 0 {
			if target, err := os.Stat(filepath.Join(dir, name)); err == nil {
				isDir, info = target.IsDir(), target
			}
		}
		entry := Entry{Name: name, Path: filepath.Join(dir, name), Dir: isDir}
		if !isDir {
			entry.Size = info.Size()
		}
		l.Entries = append(l.Entries, entry)
	}
	slices.SortFunc(l.Entries, func(a, b Entry) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return l, nil
}
