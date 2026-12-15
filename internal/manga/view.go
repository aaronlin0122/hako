package manga

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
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

// viewPath is the folder of a volume's view.
func (s *Service) viewPath(volumeID int64) string {
	return filepath.Join(s.viewDir, strconv.FormatInt(volumeID, 10))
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
		return os.RemoveAll(s.viewPath(p.VolumeID))
	}
	var hasCover bool
	if err := s.db.QueryRowContext(ctx, `SELECT has_cover FROM manga WHERE id = ?`, mangaID).Scan(&hasCover); err == nil && !hasCover {
		if data, err := os.ReadFile(comic.PagePath(s.viewPath(p.VolumeID), 0)); err == nil {
			s.writeCover(ctx, mangaID, data)
		}
	}
	return nil
}

func (s *Service) buildView(ctx context.Context, path string, volumeID int64, progress jobs.Progress) ([]comic.Page, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, library.ErrFileMissing
	}
	if s.viewExe != "" {
		return comic.BuildViewApart(ctx, s.viewExe, path, s.viewPath(volumeID), progress)
	}
	v, err := comic.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	progress(0, v.Pages())
	return comic.BuildView(ctx, v, s.viewPath(volumeID), progress)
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
	entries, err := os.ReadDir(s.viewDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	made := make(map[string]bool, len(entries))
	for _, e := range entries {
		made[e.Name()] = e.IsDir()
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
