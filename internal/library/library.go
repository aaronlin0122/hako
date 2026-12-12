// Package library manages the media library root: the folder that holds the
// anime and files sub-folders whose structure hako maintains.
package library

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/disk"
)

const settingKey = "library_root"

// Sub-folder names under the root.
const (
	AnimeDir = "anime"
	FilesDir = "files"
	// TrashDir holds what hako deleted, named <unix time>-<what>, for 30
	// days before it is deleted for good.
	TrashDir = ".hako/trash"
)

// Errors of the library root and of import sources.
var (
	ErrRootNotAbsolute = apperr.New(apperr.Invalid, "library_root_not_absolute")
	ErrSourceIsLibrary = apperr.New(apperr.Invalid, "source_is_library")
	ErrMoveOnly        = apperr.New(apperr.Invalid, "move_only")
	ErrNotSet          = apperr.New(apperr.Conflict, "library_not_set")
	ErrSourceNotFound  = apperr.New(apperr.Invalid, "source_not_found")
	ErrInvalidMode     = apperr.New(apperr.Invalid, "invalid_mode")
)

// Status describes the configured root.
type Status struct {
	Configured bool
	Root       string
	AnimeDir   string
	FilesDir   string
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
		FilesDir:   filepath.Join(root, FilesDir),
	}
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		st.Missing = true
	} else if free, err := disk.Free(root); err == nil {
		st.FreeBytes = free
	}
	return st, nil
}

// SetRoot makes root the library root, creating it and its sub-folders if
// they do not exist. Existing files are left alone.
func (s *Service) SetRoot(ctx context.Context, root string) (Status, error) {
	root = strings.TrimSpace(root)
	if !filepath.IsAbs(root) {
		return Status{}, ErrRootNotAbsolute
	}
	root = filepath.Clean(root)
	for _, dir := range []string{root, filepath.Join(root, AnimeDir), filepath.Join(root, FilesDir)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return Status{}, err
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
// Such a source must be something put by hand into dir, the anime or files
// folder the import fills, and must neither hold nor sit inside any of
// taken, the folders (relative to the root, '/'-separated) that hako
// already keeps there.
func (st Status) CheckSource(source, dir string, taken []string) (inLibrary bool, err error) {
	if !st.Configured || !Within(st.Root, source) {
		return false, nil
	}
	if !Within(dir, source) || samePath(dir, source) {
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

func samePath(a, b string) bool {
	rel, err := filepath.Rel(a, b)
	return err == nil && rel == "."
}
