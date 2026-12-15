package resources

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"strings"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/place"
)

// A folder already in the library becomes a resource where it is, and
// stops being one without its files going anywhere. Renaming, moving and
// trashing folders in the file browser keep the resources in them in step.

// Errors of tagging folders.
var (
	// ErrTagged: the folder is a resource already, or sits inside one.
	ErrTagged = apperr.New(apperr.Conflict, "folder_tagged")
	// ErrHoldsTagged: a folder in it is a resource already.
	ErrHoldsTagged = apperr.New(apperr.Conflict, "folder_holds_tagged")
)

// maxTitle is the longest title, in characters, that clean allows.
const maxTitle = 100

// Adopt publishes the folder rel (relative to the root, '/'-separated) as
// a resource in category Other, named after the folder, with the files in
// it as they are. Nothing on disk changes.
func (s *Service) Adopt(ctx context.Context, admin *auth.User, rel string) (*Resource, error) {
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	root, err := s.root(ctx)
	if err != nil {
		return nil, err
	}
	folders, err := s.publishedFolders(ctx)
	if err != nil {
		return nil, err
	}
	for _, f := range folders {
		switch {
		case within(f.folder, rel):
			return nil, ErrTagged
		case within(rel, f.folder):
			return nil, ErrHoldsTagged
		}
	}
	files, err := scan(abs(root, rel))
	if err != nil {
		return nil, err
	}
	title := []rune(strings.TrimSpace(rel[strings.LastIndex(rel, "/")+1:]))
	d := Details{Title: string(title[:min(len(title), maxTitle)]), Category: Other}
	if err := d.clean(); err != nil {
		return nil, err
	}
	id, err := s.insert(ctx, admin.ID, d, Published, rel)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if strings.HasSuffix(f.name, place.PartSuffix) {
			continue
		}
		if _, err := s.recordFile(ctx, id, f.name, f.size, string(place.StorageMove), ""); err != nil {
			_, _ = s.db.ExecContext(context.WithoutCancel(ctx), `DELETE FROM resources WHERE id = ?`, id)
			return nil, err
		}
	}
	s.coverFromPictures(ctx, id)
	return s.byID(ctx, id)
}

// Unadopt makes resource id a plain folder again: the resource, its share
// links and its cover go, its files stay where they are.
func (s *Service) Unadopt(ctx context.Context, id int64) error {
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	r, err := s.byID(ctx, id)
	if err != nil {
		return err
	}
	if r.Status != Published {
		return ErrNotFound
	}
	if err := s.jobs.Idle(ctx, importJobKind, "resourceId", id); err != nil {
		return err
	}
	return s.dropRow(ctx, r.ID)
}

// Relocate runs move, which renames the folder from to to on disk (both
// relative to the root), and records the new place of every resource at or
// under from. When the record fails the folder is moved back with undo.
func (s *Service) Relocate(ctx context.Context, from, to string, move, undo func() error) error {
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	hit, err := s.under(ctx, from)
	if err != nil {
		return err
	}
	if err := move(); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err == nil {
		defer tx.Rollback()
		now := s.now().Unix()
		for _, f := range hit {
			if _, err = tx.ExecContext(ctx, `UPDATE resources SET folder = ?, updated_at = ? WHERE id = ?`,
				to+f.folder[len(from):], now, f.id); err != nil {
				break
			}
		}
		if err == nil {
			err = tx.Commit()
		}
	}
	if err != nil {
		if uerr := undo(); uerr != nil {
			return errors.Join(err, uerr)
		}
	}
	return err
}

// Discard runs move, which takes the folder rel (relative to the root) out
// of the library, and drops every resource at or under it, as Unadopt
// does: their files went with the folder.
func (s *Service) Discard(ctx context.Context, rel string, move func() error) error {
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	hit, err := s.under(ctx, rel)
	if err != nil {
		return err
	}
	if err := move(); err != nil {
		return err
	}
	for _, f := range hit {
		if err := s.dropRow(ctx, f.id); err != nil {
			return err
		}
	}
	return nil
}

// under lists the published resources at or under rel, once no import is
// still placing files into one of them. moveMu must be held.
func (s *Service) under(ctx context.Context, rel string) ([]placedFolder, error) {
	folders, err := s.publishedFolders(ctx)
	if err != nil {
		return nil, err
	}
	var hit []placedFolder
	for _, f := range folders {
		if within(rel, f.folder) {
			if err := s.jobs.Idle(ctx, importJobKind, "resourceId", f.id); err != nil {
				return nil, err
			}
			hit = append(hit, f)
		}
	}
	return hit, nil
}

type placedFolder struct {
	id     int64
	folder string
}

// publishedFolders are the folders of the resources out of staging.
func (s *Service) publishedFolders(ctx context.Context) ([]placedFolder, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, folder FROM resources WHERE folder NOT LIKE '.hako/%'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []placedFolder
	for rows.Next() {
		var f placedFolder
		if err := rows.Scan(&f.id, &f.folder); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// within reports whether p is dir or inside it, both relative to the root
// and '/'-separated, in any case as Windows compares names.
func within(dir, p string) bool {
	return strings.EqualFold(dir, p) || len(p) > len(dir) && p[len(dir)] == '/' && strings.EqualFold(dir, p[:len(dir)])
}

// dropRow deletes resource id and what hako keeps of it outside its
// folder: share links (migration 0037), cover and thumbnails.
func (s *Service) dropRow(ctx context.Context, id int64) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM resources WHERE id = ?`, id); err != nil {
		return err
	}
	// A picture of it someone is still fetching (Windows will not delete
	// it then) is only left behind.
	for _, path := range []string{s.coverPath(id), s.smallCoverPath(id)} {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("cover not removed", "resource", id, "err", err)
		}
	}
	if err := os.RemoveAll(s.thumbDir(id)); err != nil {
		slog.Warn("thumbnails not removed", "resource", id, "err", err)
	}
	return nil
}
