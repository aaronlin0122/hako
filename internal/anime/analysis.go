package anime

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/media"
)

// Errors shown to the user.
var (
	// ErrAnalysisFailed ends an analysis job in which some files could not be
	// read, naming the first; ErrAnalysisFailedOne, one in which one could not.
	ErrAnalysisFailed    = apperr.New(apperr.Internal, "analysis_failed")
	ErrAnalysisFailedOne = apperr.New(apperr.Internal, "analysis_failed_one")
)

const analyzeJobKind = "media.analyze"

// retryAnalyze forgets the files in the job's scope that failed before:
// they would be skipped as unchanged, and the retry fail at once again.
func (s *Service) retryAnalyze(ctx context.Context, job *jobs.Job) error {
	var p analyzePayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM analysis_failures
		WHERE ? = 0 OR episode_id IN (SELECT id FROM episodes WHERE work_id = ?)`, p.WorkID, p.WorkID)
	return err
}

type analyzePayload struct {
	// WorkID limits the job to one work; 0 means every episode.
	WorkID int64 `json:"workId,omitempty"`
}

// EnqueueAnalysis queues the background job that reads each episode's
// file and makes its thumbnail and storyboard, unless one is already
// waiting. A job for one work is named after it. workID 0 covers the whole
// library, which runs at every start: it replaces the failed analysis jobs
// before it and the whole-library runs that finished, so the task list
// keeps one of them rather than a line per start.
func (s *Service) EnqueueAnalysis(ctx context.Context, workID int64) error {
	if s.tools() == nil {
		return nil
	}
	if workID != 0 {
		var title string
		if err := s.db.QueryRowContext(ctx, `SELECT title FROM works WHERE id = ?`, workID).Scan(&title); err != nil {
			return err
		}
		// One waiting for the work, or for the whole library, reads its
		// files as they are when it starts.
		var pending bool
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM jobs WHERE kind = ? AND status = ?
			AND coalesce(json_extract(payload, '$.workId'), 0) IN (0, ?))`, analyzeJobKind, jobs.Queued, workID).
			Scan(&pending); err != nil || pending {
			return err
		}
		_, err := s.jobs.Enqueue(ctx, analyzeJobKind, title, analyzePayload{WorkID: workID})
		return err
	}
	// A run over the whole library reports every unreadable file again,
	// so the failures of earlier runs would only repeat it. One that hako
	// kept crashing on stays, and no run starts on its own until the admin
	// retries or removes it: it would only crash hako again.
	if _, err := s.db.ExecContext(ctx, `DELETE FROM jobs WHERE kind = ?
		AND ((status = ? AND json_extract(error, '$.code') IS NOT ?) OR (status = ? AND subject = ''))`,
		analyzeJobKind, jobs.Failed, jobs.ErrCrashed.Code, jobs.Done); err != nil {
		return err
	}
	// One waiting for a single work does not stand in for the library.
	var pending bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM jobs WHERE kind = ?
		AND (status = ? AND coalesce(json_extract(payload, '$.workId'), 0) = 0
			OR status = ? AND json_extract(error, '$.code') IS ?))`,
		analyzeJobKind, jobs.Queued, jobs.Failed, jobs.ErrCrashed.Code).Scan(&pending); err != nil {
		return err
	}
	if pending {
		return nil
	}
	_, err := s.jobs.Enqueue(ctx, analyzeJobKind, "", analyzePayload{})
	return err
}

func (s *Service) runAnalyze(ctx context.Context, job *jobs.Job, progress jobs.Progress) error {
	var p analyzePayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM episodes WHERE path IS NOT NULL AND (? = 0 OR work_id = ?)
		ORDER BY work_id, number`, p.WorkID, p.WorkID)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	progress(0, len(ids))
	var (
		failed      int
		firstFailed int64
	)
	for i, id := range ids {
		// An import waits for no analysis: this one goes on after it, from
		// the start, where each episode read already is passed over quickly.
		if s.jobs.Wanted(ctx) {
			return jobs.ErrYield
		}
		ok, err := s.analyzeUnlessBroken(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			if failed == 0 {
				firstFailed = id
			}
			failed++
		}
		progress(i+1, len(ids))
	}
	// Episodes are compared once all of them are fingerprinted: a work
	// imported at once is compared once. Comparing takes about as long
	// per episode as reading one, so the bar counts both.
	if err := s.matchPendingSongs(ctx, func(done, total int) {
		progress(len(ids)+done, len(ids)+total)
	}); err != nil {
		return err
	}
	if failed == 0 {
		return nil
	}
	var (
		title  string
		number float64
	)
	err = s.db.QueryRowContext(ctx, `SELECT w.title, e.number FROM episodes e JOIN works w ON w.id = e.work_id
		WHERE e.id = ?`, firstFailed).Scan(&title, &number)
	if errors.Is(err, sql.ErrNoRows) {
		// Removed while it was read: its failure no longer matters.
		return nil
	}
	if err != nil {
		return err
	}
	episode := strconv.FormatFloat(number, 'f', -1, 64)
	if failed == 1 {
		return ErrAnalysisFailedOne.With("title", title, "episode", episode)
	}
	return ErrAnalysisFailed.With("count", failed, "title", title, "episode", episode)
}

// analyzeUnlessBroken analyzes one episode, unless its file failed before
// and has not changed since, and remembers the file when it fails. It
// reports whether the file could be read; an error means the job cannot
// go on.
func (s *Service) analyzeUnlessBroken(ctx context.Context, id int64) (bool, error) {
	f, err := s.episodeFile(ctx, id)
	if errors.Is(err, library.ErrFileMissing) {
		return true, nil // nothing to analyze; the work page shows the file as missing
	}
	if errors.Is(err, ErrEpisodeNotFound) {
		return true, nil // removed while the job ran
	}
	if err != nil {
		return false, err
	}
	var size, mtime int64
	err = s.db.QueryRowContext(ctx, `SELECT file_size, file_mtime FROM analysis_failures WHERE episode_id = ?`, id).
		Scan(&size, &mtime)
	if err == nil && size == f.size && mtime == f.mtime {
		slog.Info("episode analysis skipped: the file failed before and has not changed", "episode", id, "file", f.video)
		return false, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if err := s.analyzeOne(ctx, f); err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		slog.Warn("episode analysis failed", "episode", id, "err", err)
		if !fileFault(err) {
			// Not the file's fault (a full disk, a busy database, a slow
			// PC): the next run tries again.
			return false, nil
		}
		_, err := s.db.ExecContext(ctx, `INSERT INTO analysis_failures (episode_id, file_size, file_mtime, failed_at)
			VALUES (?, ?, ?, ?) ON CONFLICT (episode_id) DO UPDATE SET file_size = excluded.file_size,
			file_mtime = excluded.file_mtime, failed_at = excluded.failed_at`,
			id, f.size, f.mtime, time.Now().Unix())
		return false, err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM analysis_failures WHERE episode_id = ?`, id)
	return true, err
}

// fileFault reports whether an analysis failed for the file itself, so it
// is not read again until it changes: ffmpeg refused it, or it holds
// nothing to play. A run stopped for taking too long is not counted.
func fileFault(err error) bool {
	if errors.Is(err, media.ErrTooLong) {
		return false
	}
	exit := (*exec.ExitError)(nil)
	return errors.Is(err, ErrUnreadable) || errors.Is(err, media.ErrBadFile) || errors.As(err, &exit)
}

// analyzeOne probes an episode and makes what is still missing: the
// thumbnail, the storyboard, the fonts and the fingerprints of its songs.
// Each is tried even when one before it failed: a broken font attachment
// should not cost the episode its openings.
func (s *Service) analyzeOne(ctx context.Context, f *episodeFile) error {
	id := f.id
	info, err := s.mediaInfo(ctx, f)
	if err != nil {
		return err
	}
	var thumb, board bool
	if err := s.db.QueryRowContext(ctx, `SELECT has_thumbnail, has_storyboard FROM episode_media WHERE episode_id = ?`, id).
		Scan(&thumb, &board); err != nil {
		return err
	}
	dir := s.cacheDir(id)
	var errs []error
	step := func(err error) bool {
		errs = append(errs, err)
		return err == nil && ctx.Err() == nil
	}
	if !thumb && step(s.tools().Thumbnail(ctx, f.video, info, 640, filepath.Join(dir, "thumbnail.jpg"))) {
		_, err := s.db.ExecContext(ctx, `UPDATE episode_media SET has_thumbnail = 1 WHERE episode_id = ?`, id)
		step(err)
	}
	// Without a length there is nothing to scrub through: no storyboard.
	if !board && info.Duration > 0 && step(s.tools().Storyboard(ctx, f.video, info, filepath.Join(dir, "storyboard"))) {
		_, err := s.db.ExecContext(ctx, `UPDATE episode_media SET has_storyboard = 1 WHERE episode_id = ?`, id)
		step(err)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// Subtitles and fonts are made on first play otherwise; doing it now
	// makes that first play start sooner.
	_, err = s.storedFonts(ctx, f, info)
	step(err)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	step(s.printSongs(ctx, f, info))
	return errors.Join(errs...)
}
