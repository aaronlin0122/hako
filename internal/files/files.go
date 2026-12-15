// Package files is the library seen as cloud storage: its folders and
// files as they are on disk, made, renamed, moved and put in the trash
// from the web, with what hako keeps of them (works, series, resources)
// kept in step. A folder is tagged with the category of the item it is.
package files

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/aaronlin0122/hako/internal/anime"
	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/manga"
	"github.com/aaronlin0122/hako/internal/music"
	"github.com/aaronlin0122/hako/internal/place"
	"github.com/aaronlin0122/hako/internal/resources"
)

// Errors shown to the user.
var (
	ErrNotFound = apperr.New(apperr.NotFound, "file_not_found")
	// ErrLocked: hako keeps it where it is, as the category folders and
	// the files inside a tagged folder.
	ErrLocked      = apperr.New(apperr.Conflict, "file_locked")
	ErrNameTaken   = apperr.New(apperr.Conflict, "name_taken")
	ErrIntoItself  = apperr.New(apperr.Invalid, "move_into_itself")
	ErrNotTagged   = apperr.New(apperr.Conflict, "folder_not_tagged")
	ErrRestoreTo   = apperr.New(apperr.Conflict, "restore_target_exists")
	ErrTrashedGone = apperr.New(apperr.NotFound, "trashed_not_found")
)

// Tag is the category of the item a folder is.
type Tag string

// Tags.
const (
	Anime   Tag = "anime"
	Manga   Tag = "manga"
	General Tag = "general"
	Music   Tag = "music"
)

// Entry is a folder or file in a listing.
type Entry struct {
	Name     string
	Path     string // relative to the root, '/'-separated
	Dir      bool
	Size     int64 // 0 for a folder
	Modified time.Time
	// Tag and ItemID: the item the folder is, if any.
	Tag    Tag
	ItemID int64
	// Locked: it cannot be renamed, moved or put in the trash.
	Locked bool
	// Holds: a tagged folder is somewhere in it, not counting itself.
	Holds bool
}

// Item is a tagged folder.
type Item struct {
	Tag  Tag
	ID   int64
	Path string
}

// Listing is one folder's contents.
type Listing struct {
	Path    string // "" for the root
	Entries []Entry
	// Inside is the item the folder is or sits in, if any.
	Inside *Item
	// Closed: nothing can be made or moved into it.
	Closed bool
}

// Service reads and changes the library's folders.
type Service struct {
	db    *sql.DB
	lib   *library.Service
	res   *resources.Service
	anime *anime.Service
	manga *manga.Service
	music *music.Service
	jobs  *jobs.Runner
	now   func() time.Time
	// mu makes each change one step: a folder read as free is still free
	// when it moves.
	mu sync.Mutex
}

// Options are what a Service keeps in step with the folders.
type Options struct {
	Library   *library.Service
	Resources *resources.Service
	Anime     *anime.Service
	Manga     *manga.Service
	Music     *music.Service
	Jobs      *jobs.Runner
}

// NewService returns a Service.
func NewService(db *sql.DB, opts Options) *Service {
	return &Service{db: db, lib: opts.Library, res: opts.Resources, anime: opts.Anime, manga: opts.Manga,
		music: opts.Music, jobs: opts.Jobs, now: time.Now}
}

// clean checks rel, a path relative to the root from the client: '/'
// between names, none of them empty, a dot name (hako's own .hako among
// them) or one that Windows would read as something else.
func clean(rel string) (string, error) {
	rel = strings.Trim(rel, "/")
	if rel == "" {
		return "", nil
	}
	for _, name := range strings.Split(rel, "/") {
		if name == "" || strings.HasPrefix(name, ".") || strings.ContainsAny(name, `\:`) ||
			strings.ContainsRune(name, 0) || strings.TrimRight(name, " .") != name {
			return "", ErrNotFound
		}
	}
	return rel, nil
}

// cleanName checks a new name for a file or folder.
func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.HasPrefix(name, ".") || place.SafeName(name) != name {
		return "", library.ErrFolderName
	}
	return name, nil
}

func (s *Service) root(ctx context.Context) (string, error) {
	st, err := s.lib.Status(ctx)
	if err != nil {
		return "", err
	}
	if !st.Configured {
		return "", library.ErrNotSet
	}
	return st.Root, nil
}

func abs(root, rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }

// within reports whether p is dir or inside it, as Windows compares names.
func within(dir, p string) bool {
	if dir == "" {
		return true
	}
	return strings.EqualFold(dir, p) || len(p) > len(dir) && p[len(dir)] == '/' && strings.EqualFold(dir, p[:len(dir)])
}

func parent(rel string) string {
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		return rel[:i]
	}
	return ""
}

// items are the tagged folders. A friend's manga upload is none: the admin
// makes it a series where it is.
func (s *Service) items(ctx context.Context) ([]Item, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT 'anime', id, folder FROM works
		UNION ALL SELECT 'manga', id, folder FROM manga
		UNION ALL SELECT 'general', id, folder FROM resources WHERE folder NOT LIKE '.hako/%' AND manga = 0
		UNION ALL SELECT 'music', id, folder FROM albums`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.Tag, &it.ID, &it.Path); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// rules answers what may happen to a path, from the tagged folders.
type rules struct{ items []Item }

// item is the item rel is or sits in.
func (r rules) item(rel string) *Item {
	for i, it := range r.items {
		if within(it.Path, rel) {
			return &r.items[i]
		}
	}
	return nil
}

// tag is the item rel is.
func (r rules) tag(rel string) *Item {
	for i, it := range r.items {
		if strings.EqualFold(it.Path, rel) {
			return &r.items[i]
		}
	}
	return nil
}

// locked: rel cannot be renamed, moved or put in the trash. The root and
// the category folders are hako's; the files in a tagged folder are its
// item's to change.
func (r rules) locked(rel string) bool {
	if rel == "" || !strings.Contains(rel, "/") && slices.ContainsFunc(library.Folders, func(f string) bool {
		return strings.EqualFold(f, rel)
	}) {
		return true
	}
	// 好友 and each friend's folder in it: their uploads go there.
	if within(library.FriendsDir, rel) && strings.Count(rel, "/") <= 1 {
		return true
	}
	for _, it := range r.items {
		if within(it.Path, rel) && !strings.EqualFold(it.Path, rel) {
			return true
		}
	}
	return false
}

// under lists the items at or under rel.
func (r rules) under(rel string) []Item {
	var out []Item
	for _, it := range r.items {
		if within(rel, it.Path) {
			out = append(out, it)
		}
	}
	return out
}

// closed: nothing can be made in or moved into rel, an item's folder or
// one inside it.
func (r rules) closed(rel string) bool { return r.item(rel) != nil }

func (s *Service) rules(ctx context.Context) (rules, error) {
	items, err := s.items(ctx)
	return rules{items}, err
}

// List returns the folder rel.
func (s *Service) List(ctx context.Context, rel string) (*Listing, error) {
	rel, err := clean(rel)
	if err != nil {
		return nil, err
	}
	root, err := s.root(ctx)
	if err != nil {
		return nil, err
	}
	r, err := s.rules(ctx)
	if err != nil {
		return nil, err
	}
	dir := abs(root, rel)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || !isDir(dir) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	l := &Listing{Path: rel, Entries: []Entry{}, Inside: r.item(rel), Closed: r.closed(rel)}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || library.Clutter(e.Name(), info) {
			continue
		}
		p := path.Join(rel, e.Name())
		dir := info.IsDir()
		if info.Mode()&fs.ModeSymlink != 0 {
			if target, err := os.Stat(abs(root, p)); err == nil {
				dir, info = target.IsDir(), target
			}
		}
		entry := Entry{Name: e.Name(), Path: p, Dir: dir, Modified: info.ModTime(), Locked: r.locked(p)}
		if dir {
			under := r.under(p)
			entry.Holds = len(under) > 1 || len(under) == 1 && !strings.EqualFold(under[0].Path, p)
		}
		if !dir {
			entry.Size = info.Size()
		}
		if it := r.tag(p); it != nil {
			entry.Tag, entry.ItemID = it.Tag, it.ID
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
		return library.NaturalCompare(a.Name, b.Name)
	})
	return l, nil
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// exists reports whether something is at p.
func exists(p string) bool {
	_, err := os.Lstat(p)
	return !errors.Is(err, fs.ErrNotExist)
}

// MakeFolder makes the folder name in parent and returns its path.
func (s *Service) MakeFolder(ctx context.Context, parentRel, name string) (string, error) {
	parentRel, err := clean(parentRel)
	if err != nil {
		return "", err
	}
	if name, err = cleanName(name); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := s.root(ctx)
	if err != nil {
		return "", err
	}
	r, err := s.rules(ctx)
	if err != nil {
		return "", err
	}
	if r.closed(parentRel) {
		return "", ErrLocked
	}
	if !isDir(abs(root, parentRel)) {
		return "", ErrNotFound
	}
	rel := path.Join(parentRel, name)
	switch err := os.Mkdir(abs(root, rel), 0o755); {
	case errors.Is(err, fs.ErrExist):
		return "", ErrNameTaken
	case err != nil:
		return "", err
	}
	return rel, nil
}

// free checks that rel may be changed: it is there, not locked, and no
// job is placing files from or into it.
func (s *Service) free(ctx context.Context, root string, r rules, rel string) error {
	if err := s.settled(ctx, r, rel); err != nil {
		return err
	}
	if rel == "" || r.locked(rel) {
		return ErrLocked
	}
	if !exists(abs(root, rel)) {
		return ErrNotFound
	}
	sources, err := s.jobs.Sources(ctx)
	if err != nil {
		return err
	}
	full := abs(root, rel)
	for _, src := range sources {
		if library.Within(full, src) || library.Within(src, full) {
			return jobs.ErrImporting
		}
	}
	return nil
}

// Rename gives rel a new name in the same folder and returns its path.
func (s *Service) Rename(ctx context.Context, rel, name string) (string, error) {
	rel, err := clean(rel)
	if err != nil {
		return "", err
	}
	if name, err = cleanName(name); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := s.root(ctx)
	if err != nil {
		return "", err
	}
	r, err := s.rules(ctx)
	if err != nil {
		return "", err
	}
	to := path.Join(parent(rel), name)
	if to == rel {
		return rel, nil
	}
	return to, s.relocate(ctx, root, r, rel, to)
}

// Move puts each of rels into the folder dest and returns their new paths.
// It stops at the first that cannot move; those before it have moved.
func (s *Service) Move(ctx context.Context, rels []string, dest string) ([]string, error) {
	dest, err := clean(dest)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := s.root(ctx)
	if err != nil {
		return nil, err
	}
	if !isDir(abs(root, dest)) {
		return nil, ErrNotFound
	}
	var moved []string
	for _, rel := range rels {
		if rel, err = clean(rel); err != nil {
			return moved, err
		}
		if rel != "" && within(rel, dest) {
			return moved, ErrIntoItself
		}
		r, err := s.rules(ctx)
		if err != nil {
			return moved, err
		}
		if r.closed(dest) {
			return moved, ErrLocked
		}
		to := path.Join(dest, path.Base(rel))
		if strings.EqualFold(parent(rel), dest) {
			moved = append(moved, rel)
			continue
		}
		if err := s.relocate(ctx, root, r, rel, to); err != nil {
			return moved, err
		}
		moved = append(moved, to)
	}
	return moved, nil
}

// settled returns jobs.ErrImporting while an import still places files
// into a work or series at or under rel. Resources check their own.
func (s *Service) settled(ctx context.Context, r rules, rel string) error {
	for _, it := range r.under(rel) {
		var err error
		switch it.Tag {
		case Anime:
			err = s.anime.Settled(ctx, it.ID)
		case Manga:
			err = s.manga.Settled(ctx, it.ID)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// relocate renames rel to to, both in the library, and the works, series
// and resources in it with it. mu must be held.
func (s *Service) relocate(ctx context.Context, root string, r rules, rel, to string) error {
	if err := s.free(ctx, root, r, rel); err != nil {
		return err
	}
	from, dst := abs(root, rel), abs(root, to)
	// Only the case changes: Windows finds the old name under the new.
	if !strings.EqualFold(rel, to) && exists(dst) {
		return ErrNameTaken
	}
	back := func() error {
		return errors.Join(s.repath(ctx, to, rel), os.Rename(dst, from))
	}
	return s.res.Relocate(ctx, rel, to,
		func() error {
			if err := os.Rename(from, dst); err != nil {
				return place.InUse(err)
			}
			if err := s.repath(ctx, rel, to); err != nil {
				return errors.Join(err, os.Rename(dst, from))
			}
			return nil
		}, back)
}

// keptPaths are the columns that hold paths of works and series, relative
// to the root and '/'-separated.
var keptPaths = []struct{ table, column string }{
	{"works", "folder"},
	{"episodes", "path"},
	{"episode_subtitles", "path"},
	{"manga", "folder"},
	{"manga_volumes", "path"},
	{"albums", "folder"},
}

// repath records that what was at from, a folder relative to the root, is
// at to now: every path of a work or series at or under it, in one step.
func (s *Service) repath(ctx context.Context, from, to string) error {
	ctx = context.WithoutCancel(ctx) // half a move is worse than a late one
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// SQLite counts characters, not bytes.
	n := utf8.RuneCountInString(from)
	for _, c := range keptPaths {
		if _, err := tx.ExecContext(ctx, `UPDATE `+c.table+` SET `+c.column+` = ? || substr(`+c.column+`, ?)
			WHERE fold(`+c.column+`) = fold(?) OR fold(substr(`+c.column+`, 1, ?)) = fold(?)`,
			to, n+1, from, n+1, from+"/"); err != nil {
			return err
		}
	}
	return tx.Commit()
}
