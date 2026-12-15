package library

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/disk"
	"github.com/aaronlin0122/hako/internal/place"
)

// Errors of browsing this computer's folders.
var (
	ErrFolderNotFound   = apperr.New(apperr.NotFound, "folder_not_found")
	ErrFolderUnreadable = apperr.New(apperr.Forbidden, "folder_unreadable")
	ErrFolderName       = apperr.New(apperr.Invalid, "folder_name_invalid")
	ErrFolderExists     = apperr.New(apperr.Conflict, "folder_exists")
)

// Entry is a folder or file in a listing.
type Entry struct {
	Name string
	Path string
	Dir  bool
	Size int64
}

// Crumb is one folder on the way down to a listed one.
type Crumb struct {
	Name string
	Path string
}

// Listing is one folder's contents. Parent is "" at the top of a drive,
// where the next step up is the list of places.
type Listing struct {
	Path    string
	Parent  string
	Crumbs  []Crumb // from the top of the drive down to Path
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

// SuggestRoot is a library root to offer at first run: a Library folder on
// the built-in drive with the most room, or "" where there are no drive
// letters.
func SuggestRoot() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	best, room := "", uint64(0)
	for _, d := range Drives() {
		if !disk.Fixed(d) {
			continue
		}
		if free, err := disk.Free(d); err == nil && (best == "" || free > room) {
			best, room = d, free
		}
	}
	if best == "" {
		return ""
	}
	return filepath.Join(best, "Library")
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
	l := &Listing{Path: dir, Crumbs: crumbs(dir), Entries: []Entry{}}
	if parent := filepath.Dir(dir); parent != dir {
		l.Parent = parent
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, "$") || name == "System Volume Information" {
			continue
		}
		info, err := e.Info()
		if err != nil || Clutter(name, info) {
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
		return NaturalCompare(a.Name, b.Name)
	})
	return l, nil
}

// crumbs are the folders from the top of dir's drive down to dir.
func crumbs(dir string) []Crumb {
	var out []Crumb
	for {
		parent := filepath.Dir(dir)
		if parent == dir {
			// The drive: D: rather than D:\, / stays /.
			name := strings.TrimSuffix(dir, string(filepath.Separator))
			if name == "" {
				name = dir
			}
			out = append(out, Crumb{Name: name, Path: dir})
			break
		}
		out = append(out, Crumb{Name: filepath.Base(dir), Path: dir})
		dir = parent
	}
	slices.Reverse(out)
	return out
}

// MakeFolder makes a folder named name in parent and returns its path.
func MakeFolder(parent, name string) (string, error) {
	if !filepath.IsAbs(parent) {
		return "", ErrFolderNotFound
	}
	name = strings.TrimSpace(name)
	// A name Windows would refuse or change, or one that leaves parent.
	if name == "" || name == "." || name == ".." || place.SafeName(name) != name {
		return "", ErrFolderName
	}
	if info, err := os.Stat(parent); err != nil || !info.IsDir() {
		return "", ErrFolderNotFound
	}
	dir := filepath.Join(filepath.Clean(parent), name)
	switch err := os.Mkdir(dir, 0o755); {
	case errors.Is(err, fs.ErrExist):
		return "", ErrFolderExists
	case errors.Is(err, fs.ErrPermission):
		return "", ErrFolderUnreadable
	case err != nil:
		return "", err
	}
	return dir, nil
}

// Shortcut is a person's own folder to start browsing from.
type Shortcut struct {
	Kind  string // downloads, desktop, documents or videos
	Path  string
	Owner string // the account's folder name, as under C:\Users
}

// shortcutFolders are the folder names of each Shortcut kind under a home
// folder, the OneDrive copy where Windows moved it there.
var shortcutFolders = []struct{ kind, name string }{
	{"downloads", "Downloads"}, {"desktop", "Desktop"}, {"documents", "Documents"}, {"videos", "Videos"},
}

// Shortcuts lists the downloads, desktop, documents and videos folders of
// the people who use this computer. hako runs as a service with no home of
// its own, so on Windows it looks in every profile under the users folder.
func Shortcuts() []Shortcut {
	var homes []string
	if runtime.GOOS == "windows" {
		users := filepath.Join(os.Getenv("SystemDrive")+`\`, "Users")
		if public := os.Getenv("PUBLIC"); public != "" {
			users = filepath.Dir(public)
		}
		entries, _ := os.ReadDir(users)
		for _, e := range entries {
			switch strings.ToLower(e.Name()) {
			case "public", "default", "default user", "all users", "defaultapppool":
				continue
			}
			if info, err := e.Info(); err == nil && info.IsDir() && !hidden(info) {
				homes = append(homes, filepath.Join(users, e.Name()))
			}
		}
	} else if home, err := os.UserHomeDir(); err == nil {
		homes = []string{home}
	}
	var out []Shortcut
	for _, home := range homes {
		for _, f := range shortcutFolders {
			for _, p := range []string{filepath.Join(home, f.name), filepath.Join(home, "OneDrive", f.name)} {
				if info, err := os.Stat(p); err == nil && info.IsDir() {
					out = append(out, Shortcut{Kind: f.kind, Path: p, Owner: filepath.Base(home)})
					break
				}
			}
		}
	}
	return out
}
