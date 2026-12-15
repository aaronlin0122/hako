// Package library manages the media library root: the folder that holds one
// folder for each kind of content, whose structure hako maintains.
package library

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/disk"
)

const settingKey = "library_root"

// Folders under the root, one for each kind of content, named as the owner
// sees them in Explorer.
const (
	AnimeDir    = "動漫"
	MangaDir    = "漫畫"
	SoftwareDir = "軟體"
	BookDir     = "電子書"
	MusicDir    = "音樂"
	OtherDir    = "其他"
	// FriendsDir holds one folder for each friend, named by their user
	// name, that their uploads go into and stay in.
	FriendsDir = "好友"
	// TrashDir holds what hako deleted, named <unix time>-<what>, for 30
	// days before it is deleted for good.
	TrashDir = ".hako/trash"
	// PagesDir holds the pages made of each manga volume to read online,
	// one folder per volume, named by its id.
	PagesDir = ".hako/manga-pages"
)

// ResourceDirs are the resource categories' folders.
var ResourceDirs = []string{SoftwareDir, BookDir, MusicDir, OtherDir}

// Folders lists every kind's folder, in the order the settings show them.
var Folders = append([]string{AnimeDir, MangaDir}, ResourceDirs...)

// Errors of the library root and of import sources.
var (
	ErrRootNotAbsolute = apperr.New(apperr.Invalid, "library_root_not_absolute")
	// ErrRootUnwritable: the folder cannot be made there, as on a drive that
	// is not plugged in.
	ErrRootUnwritable  = apperr.New(apperr.Invalid, "library_root_unwritable")
	ErrSourceIsLibrary = apperr.New(apperr.Invalid, "source_is_library")
	// ErrSourceHoldsLibrary is a source the library sits inside, e.g. the
	// whole drive: importing from it would take hako's own files.
	ErrSourceHoldsLibrary = apperr.New(apperr.Invalid, "source_holds_library")
	ErrMoveOnly           = apperr.New(apperr.Invalid, "move_only")
	ErrNotSet             = apperr.New(apperr.Conflict, "library_not_set")
	ErrSourceNotFound     = apperr.New(apperr.Invalid, "source_not_found")
	ErrInvalidMode        = apperr.New(apperr.Invalid, "invalid_mode")
	// The import of a work, by anime or manga, chose nothing to bring in,
	// or chose a file from outside the folder being imported.
	ErrNothingToImport = apperr.New(apperr.Invalid, "nothing_to_import")
	ErrOutsideSource   = apperr.New(apperr.Invalid, "outside_source")
	// A file in the database is gone from the disk.
	ErrFileMissing = apperr.New(apperr.NotFound, "file_missing")
)

// Status describes the configured root.
type Status struct {
	Configured bool
	Root       string
	// AnimeDir is the full path of the anime folder.
	AnimeDir string
	// FreeBytes is the space left on the root's volume; 0 if unknown.
	FreeBytes uint64
	// Missing says the root is not a folder there: a drive not plugged in,
	// or the folder moved.
	Missing bool
}

// Service reads and changes the library root.
type Service struct{ db *sql.DB }

// NewService returns a Service using db.
func NewService(db *sql.DB) *Service { return &Service{db: db} }

// Status returns the current root, or Configured=false before setup.
func (s *Service) Status(ctx context.Context) (Status, error) {
	var root string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, settingKey).Scan(&root)
	if errors.Is(err, sql.ErrNoRows) {
		return Status{}, nil
	}
	if err != nil {
		return Status{}, err
	}
	st := Status{
		Configured: true,
		Root:       root,
		AnimeDir:   filepath.Join(root, AnimeDir),
	}
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		st.Missing = true
	} else if free, err := disk.Free(root); err == nil {
		st.FreeBytes = free
	}
	return st, nil
}

// Dir is the full path of one of Folders.
func (st Status) Dir(name string) string { return filepath.Join(st.Root, name) }

// SetRoot makes root the library root, creating it and its folders if they
// do not exist. A library laid out the old way is arranged first; other
// files are left alone.
func (s *Service) SetRoot(ctx context.Context, root string) (Status, error) {
	root = strings.TrimSpace(root)
	if !filepath.IsAbs(root) {
		return Status{}, ErrRootNotAbsolute
	}
	root = filepath.Clean(root)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return Status{}, errors.Join(ErrRootUnwritable, err)
	}
	if err := s.arrange(ctx, root); err != nil {
		slog.Warn("library not fully arranged", "err", err)
	}
	for _, name := range Folders {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			return Status{}, errors.Join(ErrRootUnwritable, err)
		}
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
		settingKey, root)
	if err != nil {
		return Status{}, err
	}
	return s.Status(ctx)
}

// Within reports whether p is root or inside it.
func Within(root, p string) bool {
	rel, err := filepath.Rel(root, filepath.Clean(p))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// CheckSource reports whether an import source is already in the library.
// Such a source must be something put by hand inside one of dirs, the
// folders (full paths) the import fills, and must neither hold nor sit
// inside any of taken, the folders (relative to the root, '/'-separated)
// that hako already keeps there.
func (st Status) CheckSource(source string, dirs []string, taken []string) (inLibrary bool, err error) {
	if !st.Configured {
		return false, nil
	}
	if !Within(st.Root, source) {
		if Within(source, st.Root) || reaches(source, st.Root) {
			return false, ErrSourceHoldsLibrary
		}
		// Reached another way (a link, a junction, another drive letter
		// for the same folder), the library is not taken for somewhere
		// else: its files would be moved out from under it.
		if reaches(st.Root, source) {
			return true, ErrSourceIsLibrary
		}
		return false, nil
	}
	if !slices.ContainsFunc(dirs, func(dir string) bool { return Within(dir, source) && !samePath(dir, source) }) {
		return true, ErrSourceIsLibrary
	}
	for _, t := range taken {
		folder := filepath.Join(st.Root, filepath.FromSlash(t))
		if Within(source, folder) || Within(folder, source) {
			return true, ErrSourceIsLibrary
		}
	}
	return true, nil
}

// reaches reports whether p is dir or inside it by what they are on disk,
// however each is spelled.
func reaches(dir, p string) bool {
	want, err := os.Stat(dir)
	if err != nil {
		return false
	}
	for q := filepath.Clean(p); ; {
		if fi, err := os.Stat(q); err == nil && os.SameFile(fi, want) {
			return true
		}
		up := filepath.Dir(q)
		if up == q {
			return false
		}
		q = up
	}
}

func samePath(a, b string) bool {
	rel, err := filepath.Rel(a, b)
	return err == nil && rel == "."
}
