// Package inbox finds what was put into the library by hand: files and
// folders dropped straight into anime, or into files and its category
// folders, that are not yet a work or a resource. The admin sorts them
// through the usual import, which moves them into place.
package inbox

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/resources"
)

// settleTime is how long nothing in an entry must change before it is
// taken as fully copied in.
const settleTime = time.Minute

// ErrNotListed is returned for a path that is not something to sort.
var ErrNotListed = apperr.New(apperr.NotFound, "inbox_not_listed")

// Kind says what an entry will become.
type Kind string

// Kinds of entries.
const (
	Anime    Kind = "anime"
	Resource Kind = "resource"
)

// Entry is one file or folder waiting to be sorted.
type Entry struct {
	// Path is relative to the library root, '/'-separated.
	Path string
	// Source is the full path, for the import.
	Source string
	Kind   Kind
	// Category is the category folder it was put in; empty when it was put
	// straight into files.
	Category   resources.Category
	IsDir      bool
	Files      int
	Size       int64
	ModifiedAt time.Time
	// Settling is true while something in it changed within the last
	// minute: it may still be copying.
	Settling bool
	Skipped  bool
}

// Service scans the library.
type Service struct {
	db  *sql.DB
	lib *library.Service
	now func() time.Time
}

// NewService returns a Service using db and the library lib.
func NewService(db *sql.DB, lib *library.Service) *Service {
	return &Service{db: db, lib: lib, now: time.Now}
}

// List returns everything waiting to be sorted, newest first. Empty folders
// and hidden names are left out. Before the library is set up it is empty.
func (s *Service) List(ctx context.Context) ([]Entry, error) {
	st, err := s.lib.Status(ctx)
	if err != nil || !st.Configured {
		return nil, err
	}
	works, err := s.folders(ctx, `SELECT folder FROM works`)
	if err != nil {
		return nil, err
	}
	published, err := s.folders(ctx, `SELECT folder FROM resources`)
	if err != nil {
		return nil, err
	}
	skipped, err := s.folders(ctx, `SELECT path FROM inbox_skipped`)
	if err != nil {
		return nil, err
	}

	var out []Entry
	add := func(rel string, kind Kind, c resources.Category) {
		e, ok := s.entry(st.Root, rel)
		if !ok {
			return
		}
		e.Kind, e.Category, e.Skipped = kind, c, skipped[strings.ToLower(rel)]
		out = append(out, e)
	}
	for _, name := range names(st.AnimeDir) {
		if !works[strings.ToLower(name)] {
			add(path.Join(library.AnimeDir, name), Anime, "")
		}
	}
	for _, name := range names(st.FilesDir) {
		c := category(name)
		if c == "" {
			add(path.Join(library.FilesDir, name), Resource, "")
			continue
		}
		for _, inner := range names(filepath.Join(st.FilesDir, name)) {
			rel := path.Join(library.FilesDir, name, inner)
			if !published[strings.ToLower(rel)] {
				add(rel, Resource, c)
			}
		}
	}
	if err := s.forgetGone(ctx, st.Root); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ModifiedAt.After(out[j].ModifiedAt) })
	return out, nil
}

// Skip leaves an entry out of the list, or puts it back.
func (s *Service) Skip(ctx context.Context, rel string, skip bool) error {
	if !skip {
		_, err := s.db.ExecContext(ctx, `DELETE FROM inbox_skipped WHERE path = ?`, rel)
		return err
	}
	list, err := s.List(ctx)
	if err != nil {
		return err
	}
	for _, e := range list {
		if strings.EqualFold(e.Path, rel) {
			_, err := s.db.ExecContext(ctx, `INSERT INTO inbox_skipped (path, skipped_at) VALUES (?, ?)
				ON CONFLICT (path) DO NOTHING`, e.Path, s.now().Unix())
			return err
		}
	}
	return ErrNotListed
}

// entry sums up the file or folder at rel. ok is false when it holds no
// files.
func (s *Service) entry(root, rel string) (e Entry, ok bool) {
	full := filepath.Join(root, filepath.FromSlash(rel))
	fi, err := os.Lstat(full)
	if err != nil {
		return e, false
	}
	e = Entry{Path: rel, Source: full, IsDir: fi.IsDir()}
	note := func(fi fs.FileInfo) {
		if t := fi.ModTime(); t.After(e.ModifiedAt) {
			e.ModifiedAt = t
		}
	}
	note(fi)
	if !fi.IsDir() {
		e.Files, e.Size = 1, fi.Size()
	} else {
		_ = filepath.WalkDir(full, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil // unreadable parts are left out
			}
			if p != full && strings.HasPrefix(d.Name(), ".") {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return nil
			}
			note(fi)
			if !d.IsDir() {
				e.Files++
				e.Size += fi.Size()
			}
			return nil
		})
	}
	e.Settling = s.now().Sub(e.ModifiedAt) < settleTime
	return e, e.Files > 0
}

// forgetGone drops skipped paths that no longer exist.
func (s *Service) forgetGone(ctx context.Context, root string) error {
	rows, err := s.db.QueryContext(ctx, `SELECT path FROM inbox_skipped`)
	if err != nil {
		return err
	}
	var gone []string
	for rows.Next() {
		var rel string
		if err := rows.Scan(&rel); err != nil {
			rows.Close()
			return err
		}
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel))); errors.Is(err, fs.ErrNotExist) {
			gone = append(gone, rel)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, rel := range gone {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM inbox_skipped WHERE path = ?`, rel); err != nil {
			return err
		}
	}
	return nil
}

// folders returns the lower-cased values of a one-column query.
func (s *Service) folders(ctx context.Context, query string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out[strings.ToLower(v)] = true
	}
	return out, rows.Err()
}

// names lists the visible names in dir; none when it cannot be read.
func names(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	return out
}

// category is the category whose folder is called name.
func category(name string) resources.Category {
	for _, c := range resources.Categories {
		if strings.EqualFold(c.Label(), name) {
			return c
		}
	}
	return ""
}
