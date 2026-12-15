// Package anime is the anime library: importing works and episode files,
// and what each user has watched.
package anime

import (
	"context"
	"database/sql"
	"errors"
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
	"github.com/aaronlin0122/hako/internal/tmdb"
)

// Errors shown to the user.
var (
	ErrWorkNotFound    = apperr.New(apperr.NotFound, "work_not_found")
	ErrEpisodeNotFound = apperr.New(apperr.NotFound, "episode_not_found")
)

// Service manages the anime library.
type Service struct {
	db        *sql.DB
	lib       *library.Service
	bgm       *bangumi.Client
	jobs      *jobs.Runner
	posterDir string
	// backdropDir caches TMDB backdrops.
	backdropDir string
	mediaDir    string
	// ffmpeg is nil while ffmpeg is missing: only browser-ready files play.
	ffmpeg atomic.Pointer[toolset]
	tmdb   *tmdb.Client
	// refreshNow wakes RunRefresh.
	refreshNow chan struct{}
	locks      sync.Map      // episode ID or file being made → *sync.Mutex
	making     chan struct{} // a place for each file ensure makes at once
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
	PosterDir   string
	BackdropDir string
	MediaDir    string
	// TMDB gives Traditional Chinese text once its key is set.
	TMDB *tmdb.Client
	// Tools and Streamer are nil when ffmpeg is missing.
	Tools    *media.Tools
	Streamer *media.Streamer
}

// NewService returns a Service and registers its jobs with opts.Jobs.
func NewService(db *sql.DB, opts Options) *Service {
	s := &Service{db: db, lib: opts.Library, bgm: opts.Bangumi, jobs: opts.Jobs, posterDir: opts.PosterDir,
		mediaDir: opts.MediaDir, backdropDir: opts.BackdropDir, tmdb: opts.TMDB, refreshNow: make(chan struct{}, 1),
		making: make(chan struct{}, 3)}
	if opts.Tools != nil {
		s.UseTools(opts.Tools, opts.Streamer)
	}
	s.jobs.Handle(importJobKind, s.runImport)
	s.jobs.HandleInBackground(analyzeJobKind, s.runAnalyze)
	s.jobs.OnRetry(analyzeJobKind, s.retryAnalyze)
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
	return s.bgm.Search(ctx, bangumi.Anime, keyword, 20)
}

// libRoot is the library root, which works' folders and episodes' files
// are stored relative to.
func (s *Service) libRoot(ctx context.Context) (string, error) {
	st, err := s.lib.Status(ctx)
	if err != nil {
		return "", err
	}
	if !st.Configured {
		return "", library.ErrNotSet
	}
	return st.Root, nil
}

type workRow struct {
	id     int64
	title  string
	folder string
	// custom marks a title the admin typed.
	custom bool
	// match is the TMDB entry the work was matched to, if any.
	match *tmdb.Match
}

const workColumns = `id, title, folder, custom_title, tmdb_kind, tmdb_id, tmdb_season`

func scanWork(row *sql.Row) (*workRow, error) {
	var (
		w      workRow
		kind   string
		tmdbID int64
		season int
	)
	if err := row.Scan(&w.id, &w.title, &w.folder, &w.custom, &kind, &tmdbID, &season); err != nil {
		return nil, err
	}
	if tmdbID != 0 {
		w.match = &tmdb.Match{Kind: kind, ID: tmdbID, Season: season}
	}
	return &w, nil
}

func (s *Service) workByBangumi(ctx context.Context, subjectID int64) (*workRow, error) {
	w, err := scanWork(s.db.QueryRowContext(ctx, `SELECT `+workColumns+` FROM works WHERE bangumi_id = ?`, subjectID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return w, err
}

func (s *Service) workByID(ctx context.Context, id int64) (*workRow, error) {
	w, err := scanWork(s.db.QueryRowContext(ctx, `SELECT `+workColumns+` FROM works WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWorkNotFound
	}
	return w, err
}

// saveWork creates the work for a Bangumi subject with its episode list
// and text, or, given its id, updates it; a work removed meanwhile is not
// made again. An existing work keeps its folder, so files stay where they
// are; title only renames it on the site, and "" keeps the one it has.
// custom marks a title the admin typed, which refreshes keep. A new work is
// R18 as Bangumi marks it; after that only the admin changes it.
//
// source is where an import takes its files from: a folder already in the
// library that holds it may become the new work's own.
//
// When TMDB could not be asked (md.stale), an existing work keeps its text
// and match and only gains episodes, and a new one is due for a refresh.
func (s *Service) saveWork(ctx context.Context, id int64, subj *bangumi.Subject, eps []bangumi.Episode, md metadata,
	title string, custom bool, source, here string) (int64, error) {
	now := time.Now().Unix()
	var tmdbKind string
	var tmdbID int64
	var tmdbSeason int
	if md.match != nil {
		tmdbKind, tmdbID, tmdbSeason = md.match.Kind, md.match.ID, md.match.Season
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if id != 0 {
		err = tx.QueryRowContext(ctx, `SELECT id FROM works WHERE id = ?`, id).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrWorkNotFound
		}
	} else {
		err = tx.QueryRowContext(ctx, `SELECT id FROM works WHERE bangumi_id = ?`, subj.ID).Scan(&id)
	}
	refreshed := now
	if md.stale {
		refreshed = 0
	}
	switch {
	case errors.Is(err, sql.ErrNoRows):
		folder := library.AnimeDir + "/" + FolderName(title, subj.Date)
		if here != "" {
			folder = here // the folder is the work, where it is
		}
		// Windows matches names regardless of case, and a removed work may
		// have left its folder: either way the files would mix.
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM works WHERE fold(folder) = fold(?))`, folder).
			Scan(&taken); err != nil {
			return 0, err
		}
		if root, err := s.libRoot(ctx); err == nil && !taken && here == "" {
			dir := filepath.Join(root, folder)
			_, err := os.Lstat(dir)
			taken = err == nil && !(source != "" && library.Within(dir, source))
		}
		if taken && here != "" {
			return 0, ErrWorkElsewhere
		}
		if taken {
			folder += " [" + strconv.FormatInt(subj.ID, 10) + "]"
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO works
			(bangumi_id, title, original_title, summary, air_date, total_episodes, folder, created_at, updated_at,
			 tmdb_kind, tmdb_id, tmdb_season, custom_title, refreshed_at, r18)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			subj.ID, title, subj.Name, md.summary, subj.Date, subj.Episodes(), folder, now, now,
			tmdbKind, tmdbID, tmdbSeason, custom, refreshed, subj.NSFW)
		if err != nil {
			return 0, err
		}
		if id, err = res.LastInsertId(); err != nil {
			return 0, err
		}
	case err != nil:
		return 0, err
	case md.stale:
		if _, err := tx.ExecContext(ctx, `UPDATE works SET total_episodes = ?, updated_at = ? WHERE id = ?`,
			subj.Episodes(), now, id); err != nil {
			return 0, err
		}
	default:
		if _, err := tx.ExecContext(ctx, `UPDATE works SET title = coalesce(nullif(?, ''), title),
			original_title = ?, summary = ?, air_date = ?, total_episodes = ?, updated_at = ?,
			tmdb_kind = ?, tmdb_id = ?, tmdb_season = ?, custom_title = ? WHERE id = ?`,
			title, subj.Name, md.summary, subj.Date, subj.Episodes(), now,
			tmdbKind, tmdbID, tmdbSeason, custom, id); err != nil {
			return 0, err
		}
	}

	for i := range eps {
		e := &eps[i]
		if e.Ep <= 0 {
			continue
		}
		text := md.episodes[e.Ep]
		update := `DO UPDATE SET title = excluded.title, summary = excluded.summary,
				air_date = excluded.air_date, duration_seconds = excluded.duration_seconds`
		if md.stale {
			update = `DO NOTHING`
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO episodes (work_id, number, title, summary, air_date, duration_seconds)
			VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (work_id, number) `+update,
			id, e.Ep, text.title, text.summary, e.AirDate, e.DurationSeconds); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

func (s *Service) posterPath(workID int64) string {
	return filepath.Join(s.posterDir, strconv.FormatInt(workID, 10)+".jpg")
}

// smallPosterPath is where the poster scaled down for tiles is kept.
func (s *Service) smallPosterPath(workID int64) string {
	return filepath.Join(s.posterDir, strconv.FormatInt(workID, 10)+".small.jpg")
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
