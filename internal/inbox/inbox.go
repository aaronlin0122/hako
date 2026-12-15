// Package inbox finds what was put into the library by hand: files and
// folders dropped straight into the anime or manga folder or a category
// folder that are not yet a work, a series or a resource. The admin sorts them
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
	"slices"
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

// A file made or written within recentWrite may still be being copied in,
// and is asked whether it is; at most maxRecent of an entry's, a Windows
// call each, every half minute.
const (
	recentWrite = time.Hour
	maxRecent   = 64
)

// ErrNotListed is returned for a path that is not something to sort.
var ErrNotListed = apperr.New(apperr.NotFound, "inbox_not_listed")

// Kind says what an entry will become.
type Kind string

// Kinds of entries.
const (
	Anime    Kind = "anime"
	Manga    Kind = "manga"
	Resource Kind = "resource"
)

// Entry is one file or folder waiting to be sorted.
type Entry struct {
	// Path is relative to the library root, '/'-separated.
	Path string
	// Source is the full path, for the import.
	Source string
	Kind   Kind
	// Category is the category folder a resource was put in; empty for
	// anime and manga.
	Category   resources.Category
	IsDir      bool
	Files      int
	Size       int64
	ModifiedAt time.Time
	// Settling is true while something in it changed within the last
	// minute, as it may still be copying, or a download in it is not done.
	Settling bool
	Skipped  bool
	// More: a folder with more than walkLimit files was only read that
	// far; Files and Size count what was read.
	More bool
}

// walkLimit is how many files of one folder a listing reads: the page asks
// every half minute, and a folder of a hundred thousand pictures would
// keep a hard disk busy.
const walkLimit = 5000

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
	// With its drive away the library looks empty: nothing to list, and the
	// paths skipped are not forgotten.
	if err != nil || !st.Configured || st.Missing {
		return nil, err
	}
	works, err := s.folders(ctx, `SELECT folder FROM works`)
	if err != nil {
		return nil, err
	}
	series, err := s.folders(ctx, `SELECT folder FROM manga`)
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
		if rel := path.Join(library.AnimeDir, name); !works[strings.ToLower(rel)] {
			add(rel, Anime, "")
		}
	}
	for _, name := range names(st.Dir(library.MangaDir)) {
		if rel := path.Join(library.MangaDir, name); !series[strings.ToLower(rel)] {
			add(rel, Manga, "")
		}
	}
	for _, c := range resources.Categories {
		for _, name := range names(st.Dir(c.Dir())) {
			rel := path.Join(c.Dir(), name)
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
	// changed is the latest a file was written or made here: a copy keeps
	// the original's write time, or marks a part done with a date long
	// past (robocopy), but the file it makes is new. recent are the files
	// made or written lately, those copies going on write: several at once
	// (robocopy /MT, two windows copying, a download) finish in any order.
	var (
		changed time.Time
		recent  []string
		// A download program's file for a download not yet done.
		downloading = library.Downloading(fi.Name())
	)
	since := s.now().Add(-recentWrite)
	note := func(p string, fi fs.FileInfo) {
		if t := fi.ModTime(); t.After(e.ModifiedAt) {
			e.ModifiedAt = t
		}
		t := latest(fi)
		if t.After(changed) {
			changed = t
		}
		if !fi.IsDir() && t.After(since) && len(recent) < maxRecent {
			recent = append(recent, p)
		}
	}
	note(full, fi)
	if !fi.IsDir() {
		e.Files, e.Size = 1, fi.Size()
	} else {
		_ = filepath.WalkDir(full, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil // unreadable parts are left out
			}
			// Past walkLimit only folders are read: their times still
			// show files being added to them.
			if e.More && !d.IsDir() {
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return nil
			}
			if p != full && library.Clutter(d.Name(), fi) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			note(p, fi)
			if !d.IsDir() {
				downloading = downloading || library.Downloading(d.Name())
				e.Files++
				e.Size += fi.Size()
				e.More = e.Files >= walkLimit
			}
			return nil
		})
	}
	// A time ahead of the clock (a drive written in another time zone, an
	// archive's dates) is no sign of a copy going on.
	age := s.now().Sub(changed)
	e.Settling = age >= 0 && age < settleTime || downloading || slices.ContainsFunc(recent, writing)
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
		// Gone only from a folder that is there: a drive or folder away for
		// now hides the path without its having gone.
		full := filepath.Join(root, filepath.FromSlash(rel))
		if _, err := os.Lstat(full); errors.Is(err, fs.ErrNotExist) {
			if _, err := os.Stat(filepath.Dir(full)); err == nil {
				gone = append(gone, rel)
			}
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

// names lists the names in dir that are not clutter; none when it cannot
// be read.
func names(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		info, err := e.Info()
		if err == nil && !library.Clutter(e.Name(), info) {
			out = append(out, e.Name())
		}
	}
	return out
}
