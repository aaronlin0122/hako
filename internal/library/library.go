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

	"github.com/aaronlin0122/hako/internal/disk"
)

const settingKey = "library_root"

// Sub-folder names under the root.
const (
	AnimeDir = "anime"
	FilesDir = "files"
)

// ErrRootNotAbsolute is returned for relative paths.
var ErrRootNotAbsolute = errors.New("請填完整路徑，例如 D:\\Library")

// Status describes the configured root.
type Status struct {
	Configured bool
	Root       string
	AnimeDir   string
	FilesDir   string
	// FreeBytes is the space left on the root's volume; 0 if unknown.
	FreeBytes uint64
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
	if free, err := disk.Free(root); err == nil {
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
