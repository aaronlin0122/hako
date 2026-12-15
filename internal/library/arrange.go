package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// The folders hako used before each kind had its own: anime, and files
// with a folder for each resource category in it.
const (
	oldAnimeDir = "anime"
	oldFilesDir = "files"
	// arrangedKey is the setting that holds the root last fully arranged,
	// arrangingKey the one whose arranging began.
	arrangedKey  = "library_arranged"
	arrangingKey = "library_arranging"
)

// Arrange moves a library laid out the old way, anime and files\<分類>,
// to one folder for each kind at the root, and points the database at
// the new places. Everything is renamed on the same drive, nothing copied.
// It can stop anywhere and is run again at the next start: what has moved
// is not moved twice, and a path in the database changes only once its
// folder is in the new place. Something whose new place is taken stays
// where it is and is reported in the error. Only a root that holds both
// old folders, with what the database knows in them, is taken for hako's:
// a folder named files that is not is left alone. Once any root is fully
// arranged, or found not laid out the old way, no root is arranged again,
// so a folder the owner later names anime is theirs, there or in a root
// the library moves to; the database is still checked, for a backup
// restored from before.
func (s *Service) Arrange(ctx context.Context) error {
	st, err := s.Status(ctx)
	if err != nil || !st.Configured || st.Missing {
		return err
	}
	return s.arrange(ctx, st.Root)
}

// Pending reports whether Arrange has folders to move.
func (s *Service) Pending(ctx context.Context) bool {
	st, err := s.Status(ctx)
	if err != nil || !st.Configured || st.Missing {
		return false
	}
	var done string
	_ = s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, arrangedKey).Scan(&done)
	return done == "" && s.oldLayout(ctx, st.Root)
}

// oldLayout reports whether root is a library hako laid out the old way:
// both old folders are there, and the database has works or resources; or,
// once arranging it began, either old folder is still there.
func (s *Service) oldLayout(ctx context.Context, root string) bool {
	var arranging string
	_ = s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, arrangingKey).Scan(&arranging)
	found := 0
	for _, old := range []string{oldAnimeDir, oldFilesDir} {
		if fi, err := os.Stat(filepath.Join(root, old)); err == nil && fi.IsDir() {
			found++
		}
	}
	if arranging == root {
		return found > 0
	}
	return found == 2 && s.holdsOurs(ctx, root)
}

// holdsOurs reports whether the old folders under root hold what the
// database knows: a resource it places in files, or a work's folder in
// anime. Folders the owner named so hold none of it.
func (s *Service) holdsOurs(ctx context.Context, root string) bool {
	var files bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM resources WHERE folder LIKE 'files/%')`).Scan(&files); err != nil {
		return false
	}
	if files {
		return true
	}
	rows, err := s.db.QueryContext(ctx, `SELECT folder FROM works`)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var folder string
		if rows.Scan(&folder) != nil || folder == "" || !filepath.IsLocal(folder) {
			continue
		}
		// Stored under 動漫 since migration 0049; anime was its old name.
		folder = strings.TrimPrefix(folder, AnimeDir+"/")
		if fi, err := os.Stat(filepath.Join(root, oldAnimeDir, folder)); err == nil && fi.IsDir() {
			return true
		}
	}
	return false
}

func (s *Service) setSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *Service) arrange(ctx context.Context, root string) error {
	var done string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, arrangedKey).Scan(&done)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	// Arranged once, the database is in the new layout, and any root it
	// moves to after is taken as one: so is a root that is not laid out
	// the old way. Folders named anime or files there are the owner's.
	if done != "" || !s.oldLayout(ctx, root) {
		if err := s.repoint(ctx, root); err != nil {
			return err
		}
		if done == root {
			return nil
		}
		return s.setSetting(ctx, arrangedKey, root)
	}
	if err := s.setSetting(ctx, arrangingKey, root); err != nil {
		return err
	}
	var clashes []string
	move := func(from, to string, merge bool) {
		if err := moveIn(filepath.Join(root, from), filepath.Join(root, to), merge); err != nil {
			clashes = append(clashes, err.Error())
		}
	}
	move(oldAnimeDir, AnimeDir, true)
	files := filepath.Join(root, oldFilesDir)
	entries, err := os.ReadDir(files)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, e := range entries {
		// A category folder joins the one at the root; what was loose
		// in files goes into 其他 only where nothing has its name.
		category := e.IsDir() && slices.Contains(ResourceDirs, e.Name())
		move(path.Join(oldFilesDir, e.Name()), newPlace(path.Join(oldFilesDir, e.Name())), category)
	}
	_ = os.Remove(files) // only once it is empty
	if err := s.repoint(ctx, root); err != nil {
		return err
	}
	if len(clashes) > 0 {
		return fmt.Errorf("left in place: %s", strings.Join(clashes, "; "))
	}
	return s.setSetting(ctx, arrangedKey, root)
}

// newPlace is where something at rel, relative to the root and in the old
// layout, belongs now: anime\x is 動漫\x, files\<分類>\x is <分類>\x, and
// what was put loose in files goes to 其他.
func newPlace(rel string) string {
	first, rest, _ := strings.Cut(rel, "/")
	switch {
	case first == oldAnimeDir:
		return path.Join(AnimeDir, rest)
	case first != oldFilesDir || rest == "":
		return rel
	}
	category, _, _ := strings.Cut(rest, "/")
	if slices.Contains(ResourceDirs, category) {
		return rest
	}
	return path.Join(OtherDir, rest)
}

// moveIn renames from to to. With merge, a folder whose new place is
// already a folder has its contents renamed into it one by one instead, and
// is removed once empty; each of those must find its own place free, so a
// work or resource never shares a folder with something of the owner's.
func moveIn(from, to string, merge bool) error {
	fi, err := os.Lstat(from)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	target, err := os.Lstat(to)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		return os.Rename(from, to)
	}
	if err != nil {
		return err
	}
	if !merge || !fi.IsDir() || !target.IsDir() {
		return fmt.Errorf("%s: %w", to, fs.ErrExist)
	}
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		errs = append(errs, moveIn(filepath.Join(from, e.Name()), filepath.Join(to, e.Name()), false))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return os.Remove(from)
}

// repoint changes the database's paths that are still in the old layout,
// each once its folder has moved. Works and episodes are stored under
// 動漫 already (migration 0049): the old anime folder becomes it.
func (s *Service) repoint(ctx context.Context, root string) error {
	moved := func(rel string) (string, bool) {
		to := newPlace(rel)
		if to == rel {
			return "", false
		}
		_, oldErr := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
		_, newErr := os.Lstat(filepath.Join(root, filepath.FromSlash(to)))
		return to, errors.Is(oldErr, fs.ErrNotExist) && newErr == nil
	}
	for _, q := range []struct{ list, set string }{
		{`SELECT folder FROM resources WHERE folder LIKE 'files/%'`, `UPDATE resources SET folder = ? WHERE folder = ?`},
		{`SELECT path FROM inbox_skipped WHERE path LIKE 'files/%' OR path LIKE 'anime/%'`,
			`UPDATE OR REPLACE inbox_skipped SET path = ? WHERE path = ?`},
	} {
		rows, err := s.db.QueryContext(ctx, q.list)
		if err != nil {
			return err
		}
		var olds []string
		for rows.Next() {
			var rel string
			if err := rows.Scan(&rel); err != nil {
				rows.Close()
				return err
			}
			olds = append(olds, rel)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, rel := range olds {
			if to, ok := moved(rel); ok {
				if _, err := s.db.ExecContext(ctx, q.set, to, rel); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
