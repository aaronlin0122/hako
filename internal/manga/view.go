package manga

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/atomicfile"
	"github.com/aaronlin0122/hako/internal/comic"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/picture"
)

const viewJobKind = "manga.view"

// Covers are kept this wide at most: twice the largest tile.
const coverWidth = 600

type viewPayload struct {
	VolumeID int64 `json:"volumeId"`
}

// viewDir is the folder of every volume's view, on the library's drive.
func (s *Service) viewDir(ctx context.Context) (string, error) {
	root, err := s.root(ctx)
	if err != nil {
		return "", err
	}
	return abs(root, library.PagesDir), nil
}

// viewPath is the folder a volume's view is made in.
func (s *Service) viewPath(ctx context.Context, volumeID int64) (string, error) {
	dir, err := s.viewDir(ctx)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, strconv.FormatInt(volumeID, 10)), nil
}

// oldViewPath is where a volume's view was made before views moved to the
// library's drive; "" for none.
func (s *Service) oldViewPath(volumeID int64) string {
	if s.oldViewDir == "" {
		return ""
	}
	return filepath.Join(s.oldViewDir, strconv.FormatInt(volumeID, 10))
}

// madeView is the folder of a volume's view as it is: in the library, or
// where it was made before, until MovePages has moved it.
func (s *Service) madeView(ctx context.Context, volumeID int64) (string, error) {
	p, err := s.viewPath(ctx, volumeID)
	if err != nil {
		return "", err
	}
	if old := s.oldViewPath(volumeID); old != "" {
		if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
			if _, err := os.Stat(old); err == nil {
				return old, nil
			}
		}
	}
	return p, nil
}

// dropView removes a volume's view, wherever it is.
func (s *Service) dropView(ctx context.Context, volumeID int64) {
	if p, err := s.viewPath(ctx, volumeID); err == nil {
		_ = os.RemoveAll(p)
	}
	if old := s.oldViewPath(volumeID); old != "" {
		_ = os.RemoveAll(old)
	}
}

// MovePages moves the views made before views lived on the library's drive
// into it, and removes their old folder once it is empty. Until a view is
// moved it is read where it is; one that cannot be moved stays there for
// the next start to try again.
func (s *Service) MovePages(ctx context.Context) error {
	if s.oldViewDir == "" {
		return nil
	}
	entries, err := os.ReadDir(s.oldViewDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	dir, err := s.viewDir(ctx)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		from := filepath.Join(s.oldViewDir, e.Name())
		id, err := strconv.ParseInt(e.Name(), 10, 64)
		if err != nil || !e.IsDir() {
			_ = os.RemoveAll(from) // a view cut short while it was made
			continue
		}
		to := filepath.Join(dir, e.Name())
		if err := movePages(from, to); err != nil {
			slog.Warn("manga pages not moved", "volume", id, "err", err)
			continue
		}
		// Taken out while it moved: it goes.
		var kept bool
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM manga_volumes WHERE id = ?)`, id).Scan(&kept); err == nil && !kept {
			_ = os.RemoveAll(to)
		}
	}
	_ = os.Remove(s.oldViewDir) // only once empty
	return nil
}

// movePages moves the view at from to to: renamed on one drive, else
// copied whole beside it, put in place, and removed from where it was. A
// view already at to, made again since, wins.
func movePages(from, to string) error {
	if _, err := os.Stat(to); err == nil {
		return os.RemoveAll(from)
	}
	if err := os.Rename(from, to); err == nil {
		return nil
	}
	tmp := to + ".moving"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := copyTree(from, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	if err := os.Rename(tmp, to); err != nil {
		_ = os.RemoveAll(tmp)
		if _, statErr := os.Stat(to); statErr != nil {
			return err
		}
	}
	return os.RemoveAll(from)
}

// copyTree copies the folder from, and the files in it, to the new folder
// to.
func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(dst, 0o755)
		case d.Type().IsRegular():
			return copyFile(p, dst)
		}
		return nil
	})
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func (s *Service) coverPath(mangaID int64) string {
	return filepath.Join(s.coverDir, strconv.FormatInt(mangaID, 10)+".jpg")
}

// queueView queues the making of a volume's pages.
func (s *Service) queueView(ctx context.Context, volumeID int64) error {
	var title string
	var num float64
	var name string
	err := s.db.QueryRowContext(ctx, `SELECT m.title, coalesce(v.number, 0), v.name FROM manga_volumes v
		JOIN manga m ON m.id = v.manga_id WHERE v.id = ?`, volumeID).Scan(&title, &num, &name)
	if err != nil {
		return err
	}
	subject := title + " / " + name
	if num > 0 {
		subject = fmt.Sprintf("%s / %s", title, strconv.FormatFloat(num, 'f', -1, 64))
	}
	_, err = s.jobs.Enqueue(ctx, viewJobKind, subject, viewPayload{VolumeID: volumeID})
	return err
}

// runView makes a volume's view, and the series' cover from its first page
// when the series has none.
func (s *Service) runView(ctx context.Context, job *jobs.Job, progress jobs.Progress) error {
	var p viewPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return err
	}
	var rel string
	var mangaID int64
	err := s.db.QueryRowContext(ctx, `SELECT path, manga_id FROM manga_volumes WHERE id = ?`, p.VolumeID).Scan(&rel, &mangaID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // removed before its view was made: nothing to make
	}
	if err != nil {
		return err
	}
	root, err := s.root(ctx)
	if err != nil {
		return err
	}
	pages, err := s.buildView(ctx, abs(root, rel), p.VolumeID, progress)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		code := apperr.ErrInternal.Code
		var ae *apperr.Error
		if errors.As(err, &ae) {
			code = ae.Code
		} else {
			slog.Warn("volume pages not made", "volume", p.VolumeID, "err", err)
		}
		_, _ = s.db.ExecContext(ctx, `UPDATE manga_volumes SET view = 'failed', view_error = ? WHERE id = ?`, code, p.VolumeID)
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE manga_volumes SET view = 'ready', view_error = '', pages = ?, view_at = ?
		WHERE id = ?`, len(pages), time.Now().UnixMilli(), p.VolumeID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		// Taken out while its pages were made: they go with it, and there
		// is nothing more to do.
		s.dropView(ctx, p.VolumeID)
		return nil
	}
	if old := s.oldViewPath(p.VolumeID); old != "" {
		_ = os.RemoveAll(old) // made again in the library
	}
	var hasCover bool
	if err := s.db.QueryRowContext(ctx, `SELECT has_cover FROM manga WHERE id = ?`, mangaID).Scan(&hasCover); err == nil && !hasCover {
		if dir, err := s.viewPath(ctx, p.VolumeID); err != nil {
			slog.Warn("manga cover not made", "volume", p.VolumeID, "err", err)
		} else if data, err := os.ReadFile(comic.PagePath(dir, 0)); err == nil {
			s.writeCover(ctx, mangaID, data)
		}
	}
	return nil
}

func (s *Service) buildView(ctx context.Context, path string, volumeID int64, progress jobs.Progress) ([]comic.Page, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, library.ErrFileMissing
	}
	dir, err := s.viewPath(ctx, volumeID)
	if err != nil {
		return nil, err
	}
	if s.viewExe != "" {
		return comic.BuildViewApart(ctx, s.viewExe, path, dir, progress)
	}
	v, err := comic.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	progress(0, v.Pages())
	return comic.BuildView(ctx, v, dir, progress)
}

// saveCover sets the series' cover from a picture on Bangumi. A failure is
// logged: the first page will do.
func (s *Service) saveCover(ctx context.Context, mangaID int64, url string) {
	data, err := s.bgm.Image(ctx, url)
	if err != nil {
		slog.Warn("manga cover not fetched", "manga", mangaID, "err", err)
		return
	}
	s.writeCover(ctx, mangaID, data)
}

// writeCover keeps data, scaled down to coverWidth, as the series' cover.
func (s *Service) writeCover(ctx context.Context, mangaID int64, data []byte) {
	if scaled, ok := picture.Shrink(ctx, data, coverWidth, math.MaxInt); ok {
		data = scaled
	} else if ctx.Err() != nil {
		return // stopping: the cover stays as it was
	}
	if err := atomicfile.Write(s.coverPath(mangaID), data); err != nil {
		slog.Warn("manga cover not written", "manga", mangaID, "err", err)
		return
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE manga SET has_cover = 1, cover_at = ? WHERE id = ?`,
		time.Now().UnixMilli(), mangaID); err != nil {
		slog.Warn("manga cover not recorded", "manga", mangaID, "err", err)
	}
}

// Recheck queues the pages again of each volume whose made pages are gone,
// as after restoring a backup on another computer, and of each left
// pending by a job that was lost. One whose job hako kept crashing on is
// failed instead: queued again, it would only crash hako again.
func (s *Service) Recheck(ctx context.Context) error {
	// A newer job for it, as 重新製作 queues, stands for it instead.
	if _, err := s.db.ExecContext(ctx, `UPDATE manga_volumes SET view = 'failed', view_error = ?
		WHERE view = 'pending' AND id IN (SELECT json_extract(payload, '$.volumeId') FROM jobs
			WHERE kind = ? AND status = ? AND json_extract(error, '$.code') IS ?)
		AND id NOT IN (SELECT json_extract(payload, '$.volumeId') FROM jobs WHERE kind = ? AND status IN (?, ?))`,
		jobs.ErrCrashed.Code, viewJobKind, jobs.Failed, jobs.ErrCrashed.Code,
		viewJobKind, jobs.Queued, jobs.Running); err != nil {
		return err
	}
	// A view is made in a folder of its own and renamed into place only once
	// it is whole: one listing tells which volumes have theirs, without
	// reading thousands of page lists.
	// Views not yet moved to the library count as made: the old folder is
	// listed first, so one moved between the two listings is still seen.
	dir, err := s.viewDir(ctx)
	if err != nil {
		return err
	}
	made := map[string]bool{}
	for _, d := range []string{s.oldViewDir, dir} {
		if d == "" {
			continue
		}
		entries, err := os.ReadDir(d)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		for _, e := range entries {
			made[e.Name()] = made[e.Name()] || e.IsDir()
		}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, view FROM manga_volumes WHERE view != 'failed'`)
	if err != nil {
		return err
	}
	var redo []int64
	for rows.Next() {
		var id int64
		var view string
		if err := rows.Scan(&id, &view); err != nil {
			rows.Close()
			return err
		}
		if !made[strconv.FormatInt(id, 10)] || view == "pending" {
			redo = append(redo, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	queued, err := s.queuedViews(ctx)
	if err != nil {
		return err
	}
	for _, id := range redo {
		if queued[id] {
			continue
		}
		if err := s.Rebuild(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// retryView shows a volume whose failed job is tried again as being made,
// not as unreadable, while it waits and runs.
func (s *Service) retryView(ctx context.Context, job *jobs.Job) error {
	var p viewPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE manga_volumes SET view = 'pending', view_error = ''
		WHERE id = ? AND view = 'failed'`, p.VolumeID)
	return err
}

// queuedViews are the volumes whose pages a job waits to make or is making.
func (s *Service) queuedViews(ctx context.Context) (map[int64]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT payload FROM jobs WHERE kind = ? AND status IN (?, ?)`,
		viewJobKind, jobs.Queued, jobs.Running)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var p viewPayload
		if json.Unmarshal(payload, &p) == nil {
			out[p.VolumeID] = true
		}
	}
	return out, rows.Err()
}
