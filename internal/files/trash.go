package files

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"time"

	"github.com/aaronlin0122/hako/internal/anime"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/manga"
	"github.com/aaronlin0122/hako/internal/place"
	"github.com/aaronlin0122/hako/internal/resources"
)

// Trashed is something the file browser put in the trash.
type Trashed struct {
	ID        int64
	Name      string
	Original  string // where it was, relative to the root
	Dir       bool
	Size      int64
	DeletedAt time.Time
	// GoneAt is when the cleanup deletes it for good.
	GoneAt time.Time
}

// Trash puts each of rels in the library's trash, where it is kept for
// resources.TrashKept. A tagged folder stops being its item: that does not
// come back with it. It stops at the first that cannot go; those before it
// have gone.
func (s *Service) Trash(ctx context.Context, rels []string, userID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := s.root(ctx)
	if err != nil {
		return err
	}
	for _, rel := range rels {
		if rel, err = clean(rel); err != nil {
			return err
		}
		r, err := s.rules(ctx)
		if err != nil {
			return err
		}
		if err := s.free(ctx, root, r, rel); err != nil {
			return err
		}
		if err := s.trashOne(ctx, root, rel, userID); err != nil {
			return err
		}
		if err := s.drop(ctx, r.under(rel)); err != nil {
			return err
		}
	}
	return nil
}

// drop forgets the works and series whose folders went to the trash, with
// everyone's progress in them. Resources forget their own.
func (s *Service) drop(ctx context.Context, items []Item) error {
	ctx = context.WithoutCancel(ctx) // the folders are gone already
	var errs []error
	for _, it := range items {
		switch it.Tag {
		case Anime:
			errs = append(errs, s.anime.RemoveWork(ctx, it.ID, false))
		case Manga:
			errs = append(errs, s.manga.RemoveSeries(ctx, it.ID, false))
		case Music:
			errs = append(errs, s.music.Remove(ctx, it.ID))
		}
	}
	return errors.Join(errs...)
}

func (s *Service) trashOne(ctx context.Context, root, rel string, userID int64) error {
	full := abs(root, rel)
	fi, err := os.Lstat(full)
	if err != nil {
		return ErrNotFound
	}
	size := fi.Size()
	if fi.IsDir() {
		size = treeSize(full)
	}
	now := s.now()
	// A folder of its own in the trash keeps the name as it was, and is
	// named as the cleanup reads it: <unix time>-<what>.
	holder := ""
	for n := 1; ; n++ {
		holder = library.TrashDir + "/" + strconv.FormatInt(now.Unix(), 10) + "-files-" + strconv.Itoa(n)
		if !exists(abs(root, holder)) {
			break
		}
	}
	trashPath := holder + "/" + path.Base(rel)
	dst := abs(root, trashPath)
	err = s.res.Discard(ctx, rel, func() error {
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.Rename(full, dst); err != nil {
			_ = os.Remove(filepath.Dir(dst))
			return place.InUse(err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	var by sql.NullInt64
	if userID != 0 {
		by = sql.NullInt64{Int64: userID, Valid: true}
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO trashed (trash_path, original, is_dir, size_bytes, deleted_by, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?)`, trashPath, rel, fi.IsDir(), size, by, now.Unix())
	return err
}

// treeSize adds up the files under dir.
func treeSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

// ListTrash returns what is in the trash, newest first. What the cleanup
// or someone else took from it since is forgotten.
func (s *Service) ListTrash(ctx context.Context) ([]Trashed, error) {
	root, err := s.root(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, trash_path, original, is_dir, size_bytes, deleted_at
		FROM trashed ORDER BY deleted_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Trashed{}
	var gone []int64
	for rows.Next() {
		var t Trashed
		var trashPath string
		var at int64
		if err := rows.Scan(&t.ID, &trashPath, &t.Original, &t.Dir, &t.Size, &at); err != nil {
			return nil, err
		}
		if !exists(abs(root, trashPath)) {
			gone = append(gone, t.ID)
			continue
		}
		t.Name = path.Base(trashPath)
		t.DeletedAt = time.Unix(at, 0)
		t.GoneAt = t.DeletedAt.Add(resources.TrashKept)
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for _, id := range gone {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM trashed WHERE id = ?`, id); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) trashed(ctx context.Context, id int64) (trashPath, original string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT trash_path, original FROM trashed WHERE id = ?`, id).Scan(&trashPath, &original)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrTrashedGone
	}
	return trashPath, original, err
}

// Restore puts trashed id back where it was and returns its path. It comes
// back as plain files: a folder that was an item is not one again.
func (s *Service) Restore(ctx context.Context, id int64) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := s.root(ctx)
	if err != nil {
		return "", err
	}
	trashPath, original, err := s.trashed(ctx, id)
	if err != nil {
		return "", err
	}
	r, err := s.rules(ctx)
	if err != nil {
		return "", err
	}
	if r.closed(parent(original)) {
		return "", ErrLocked
	}
	from, to := abs(root, trashPath), abs(root, original)
	if !exists(from) {
		return "", ErrTrashedGone
	}
	if exists(to) {
		return "", ErrRestoreTo
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(from, to); err != nil {
		return "", place.InUse(err)
	}
	_ = os.Remove(filepath.Dir(from))
	_, err = s.db.ExecContext(ctx, `DELETE FROM trashed WHERE id = ?`, id)
	return original, err
}

// Purge deletes trashed id for good.
func (s *Service) Purge(ctx context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := s.root(ctx)
	if err != nil {
		return err
	}
	trashPath, _, err := s.trashed(ctx, id)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(abs(root, path.Dir(trashPath))); err != nil {
		return place.InUse(err)
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM trashed WHERE id = ?`, id)
	return err
}

// Open returns the file rel on this computer, to send.
func (s *Service) Open(ctx context.Context, rel string) (string, error) {
	rel, err := clean(rel)
	if err != nil || rel == "" {
		return "", ErrNotFound
	}
	root, err := s.root(ctx)
	if err != nil {
		return "", err
	}
	full := abs(root, rel)
	fi, err := os.Stat(full)
	if err != nil || !fi.Mode().IsRegular() {
		return "", ErrNotFound
	}
	return full, nil
}

// Tag makes the folder rel an item of category tag, where it is: 一般 or
// 音樂. Anime and manga go through their imports, which choose the work.
func (s *Service) Tag(ctx context.Context, rel string, tag Tag, admin *auth.User) (int64, error) {
	rel, err := clean(rel)
	if err != nil {
		return 0, err
	}
	if tag != General && tag != Music {
		return 0, ErrLocked
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := s.root(ctx)
	if err != nil {
		return 0, err
	}
	r, err := s.rules(ctx)
	if err != nil {
		return 0, err
	}
	if err := s.taggable(ctx, root, r, rel); err != nil {
		return 0, err
	}
	if tag == Music {
		a, err := s.music.Adopt(ctx, rel)
		if err != nil {
			return 0, err
		}
		return a.ID, nil
	}
	res, err := s.res.Adopt(ctx, admin, rel)
	if err != nil {
		return 0, err
	}
	return res.ID, nil
}

// taggable checks that the folder rel may become an item where it is: it
// is free, a folder, and neither an item, in one nor holding one.
func (s *Service) taggable(ctx context.Context, root string, r rules, rel string) error {
	if err := s.free(ctx, root, r, rel); err != nil {
		return err
	}
	if r.item(rel) != nil {
		return resources.ErrTagged
	}
	if len(r.under(rel)) > 0 {
		return resources.ErrHoldsTagged
	}
	if !isDir(abs(root, rel)) {
		return ErrNotFound
	}
	return nil
}

// here cleans rel and checks, with mu held, that it may become an item.
func (s *Service) here(ctx context.Context, rel string) (string, error) {
	rel, err := clean(rel)
	if err != nil {
		return "", err
	}
	root, err := s.root(ctx)
	if err != nil {
		return "", err
	}
	r, err := s.rules(ctx)
	if err != nil {
		return "", err
	}
	return rel, s.taggable(ctx, root, r, rel)
}

// PreviewAnime is what making the folder rel a work where it is would do.
func (s *Service) PreviewAnime(ctx context.Context, rel string, subjectID int64, title string) (*anime.Preview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rel, err := s.here(ctx, rel)
	if err != nil {
		return nil, err
	}
	return s.anime.PreviewHere(ctx, rel, subjectID, title)
}

// TagAnime makes the folder rel the work req names, where it is: its files
// keep their names and places.
func (s *Service) TagAnime(ctx context.Context, rel string, req anime.ImportRequest) (workID, jobID int64, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if req.Here, err = s.here(ctx, rel); err != nil {
		return 0, 0, err
	}
	return s.anime.StartImport(ctx, req)
}

// PreviewManga is what making the folder rel a series where it is would do.
func (s *Service) PreviewManga(ctx context.Context, rel string, subjectID int64, title string) (*manga.Preview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rel, err := s.here(ctx, rel)
	if err != nil {
		return nil, err
	}
	return s.manga.PreviewHere(ctx, rel, subjectID, title)
}

// TagManga makes the folder rel the series req names, where it is: its
// volumes keep their names and places.
func (s *Service) TagManga(ctx context.Context, rel string, req manga.ImportRequest) (mangaID, jobID int64, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if req.Here, err = s.here(ctx, rel); err != nil {
		return 0, 0, err
	}
	return s.manga.StartImport(ctx, req)
}

// Untag makes the folder rel plain again; its files stay.
func (s *Service) Untag(ctx context.Context, rel string) error {
	rel, err := clean(rel)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.rules(ctx)
	if err != nil {
		return err
	}
	it := r.tag(rel)
	switch {
	case it != nil && it.Tag == General:
		return s.res.Unadopt(ctx, it.ID)
	case it != nil && it.Tag == Music:
		return s.music.Remove(ctx, it.ID)
	}
	return ErrNotTagged
}
