// Package anime is the anime library: importing works and episode files,
// and what each user has watched.
package anime

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/bangumi"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/media"
)

// Errors shown to the user.
var (
	ErrWorkNotFound    = apperr.New(apperr.NotFound, "work_not_found")
	ErrEpisodeNotFound = apperr.New(apperr.NotFound, "episode_not_found")
	ErrFileMissing     = apperr.New(apperr.NotFound, "file_missing")
)

// Service manages the anime library.
type Service struct {
	db        *sql.DB
	lib       *library.Service
	bgm       *bangumi.Client
	jobs      *jobs.Runner
	posterDir string
	mediaDir  string
	// ffmpeg is nil while ffmpeg is missing: only browser-ready files play.
	ffmpeg atomic.Pointer[toolset]
	locks  sync.Map // episode ID → *sync.Mutex
}

type toolset struct {
	tools    *media.Tools
	streamer *media.Streamer
}

// Options are what a Service needs besides the database.
type Options struct {
	Library *library.Service
	Bangumi *bangumi.Client
	Jobs    *jobs.Runner
	// PosterDir caches work posters; MediaDir caches what is made from
	// episode files. Both lie outside the media library.
	PosterDir string
	MediaDir  string
	// Tools and Streamer are nil when ffmpeg is missing.
	Tools    *media.Tools
	Streamer *media.Streamer
}

// NewService returns a Service and registers its jobs with opts.Jobs.
func NewService(db *sql.DB, opts Options) *Service {
	s := &Service{db: db, lib: opts.Library, bgm: opts.Bangumi, jobs: opts.Jobs, posterDir: opts.PosterDir,
		mediaDir: opts.MediaDir}
	if opts.Tools != nil {
		s.UseTools(opts.Tools, opts.Streamer)
	}
	s.jobs.Handle(importJobKind, s.runImport)
	s.jobs.Handle(analyzeJobKind, s.runAnalyze)
	return s
}

// UseTools starts using ffmpeg, once it has been installed while hako runs.
func (s *Service) UseTools(t *media.Tools, st *media.Streamer) {
	s.ffmpeg.Store(&toolset{tools: t, streamer: st})
}

// HasTools reports whether ffmpeg is in use.
func (s *Service) HasTools() bool { return s.ffmpeg.Load() != nil }

// tools is nil while ffmpeg is missing. Once set it stays set.
func (s *Service) tools() *media.Tools {
	if t := s.ffmpeg.Load(); t != nil {
		return t.tools
	}
	return nil
}

func (s *Service) streamer() *media.Streamer { return s.ffmpeg.Load().streamer }

// Search finds anime on Bangumi.
func (s *Service) Search(ctx context.Context, keyword string) ([]bangumi.Subject, error) {
	return s.bgm.Search(ctx, keyword, 20)
}

// animeRoot is <library>/anime.
func (s *Service) animeRoot(ctx context.Context) (string, error) {
	st, err := s.lib.Status(ctx)
	if err != nil {
		return "", err
	}
	if !st.Configured {
		return "", library.ErrNotSet
	}
	return st.AnimeDir, nil
}

type workRow struct {
	id     int64
	title  string
	folder string
}

func (s *Service) workByBangumi(ctx context.Context, subjectID int64) (*workRow, error) {
	var w workRow
	err := s.db.QueryRowContext(ctx, `SELECT id, title, folder FROM works WHERE bangumi_id = ?`, subjectID).
		Scan(&w.id, &w.title, &w.folder)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &w, err
}

func (s *Service) workByID(ctx context.Context, id int64) (*workRow, error) {
	var w workRow
	err := s.db.QueryRowContext(ctx, `SELECT id, title, folder FROM works WHERE id = ?`, id).
		Scan(&w.id, &w.title, &w.folder)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWorkNotFound
	}
	return &w, err
}

// saveWork creates or updates the work for a Bangumi subject with its
// episode list. An existing work keeps its folder, so files stay where they
// are; title only renames it on the site.
func (s *Service) saveWork(ctx context.Context, subj *bangumi.Subject, eps []bangumi.Episode, title string) (int64, error) {
	now := time.Now().Unix()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var id int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM works WHERE bangumi_id = ?`, subj.ID).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		folder := FolderName(title, subj.Date)
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM works WHERE folder = ?)`, folder).
			Scan(&taken); err != nil {
			return 0, err
		}
		if taken {
			folder += " [" + strconv.FormatInt(subj.ID, 10) + "]"
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO works
			(bangumi_id, title, original_title, summary, air_date, total_episodes, folder, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			subj.ID, title, subj.Name, subj.Summary, subj.Date, subj.Episodes(), folder, now, now)
		if err != nil {
			return 0, err
		}
		if id, err = res.LastInsertId(); err != nil {
			return 0, err
		}
	case err != nil:
		return 0, err
	default:
		if _, err := tx.ExecContext(ctx, `UPDATE works SET title = ?, original_title = ?, summary = ?,
			air_date = ?, total_episodes = ?, updated_at = ? WHERE id = ?`,
			title, subj.Name, subj.Summary, subj.Date, subj.Episodes(), now, id); err != nil {
			return 0, err
		}
	}

	for i := range eps {
		e := &eps[i]
		if e.Ep <= 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO episodes (work_id, number, title, air_date, duration_seconds)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (work_id, number) DO UPDATE SET
				title = excluded.title, air_date = excluded.air_date, duration_seconds = excluded.duration_seconds`,
			id, e.Ep, e.Title(), e.AirDate, e.DurationSeconds); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

// fetchPoster caches the subject's cover the first time a work is saved.
// A missing poster is not an error: the shelf shows the title instead.
func (s *Service) fetchPoster(ctx context.Context, workID int64, subj *bangumi.Subject) {
	var has bool
	if err := s.db.QueryRowContext(ctx, `SELECT has_poster FROM works WHERE id = ?`, workID).Scan(&has); err != nil || has {
		return
	}
	src := subj.Images.Medium
	if src == "" {
		src = subj.Images.Large
	}
	if src == "" {
		return
	}
	data, err := s.bgm.Image(ctx, src)
	if err == nil {
		err = writeFileAtomic(s.posterPath(workID), data)
	}
	if err == nil {
		_, err = s.db.ExecContext(ctx, `UPDATE works SET has_poster = 1 WHERE id = ?`, workID)
	}
	if err != nil {
		slog.Warn("poster not saved", "work", workID, "err", err)
	}
}

func (s *Service) posterPath(workID int64) string {
	return filepath.Join(s.posterDir, strconv.FormatInt(workID, 10)+".jpg")
}

// PosterFile returns the cached poster's path, or ErrWorkNotFound.
func (s *Service) PosterFile(ctx context.Context, workID int64) (string, error) {
	var has bool
	err := s.db.QueryRowContext(ctx, `SELECT has_poster FROM works WHERE id = ?`, workID).Scan(&has)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !has) {
		return "", ErrWorkNotFound
	}
	return s.posterPath(workID), err
}

func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
