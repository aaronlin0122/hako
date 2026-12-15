package anime

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/media"
	"github.com/aaronlin0122/hako/internal/place"
)

// WorkSummary is one work as the admin's list shows it.
type WorkSummary struct {
	ID            int64
	Title         string
	OriginalTitle string
	AirDate       string
	// Folder is the work's folder in the library, '/'-separated.
	Folder string
	// CustomTitle is true when the admin typed the title.
	CustomTitle bool
	R18         bool
	// Episodes counts the episodes that have a file; Missing those whose
	// file is no longer there.
	Episodes      int
	Missing       int
	TotalEpisodes int
	// Unreadable counts episodes whose file analysis could not read.
	Unreadable int
	SizeBytes  int64
	HasPoster  bool
	ImagesAt   int64
	CreatedAt  time.Time
	// LastWatchedAt is when anyone last watched it; nil if nobody has.
	LastWatchedAt *time.Time
}

// Works lists every work, newest first, with how its files stand.
func (s *Service) Works(ctx context.Context) ([]WorkSummary, error) {
	root, err := s.libRoot(ctx)
	if err != nil {
		return nil, err
	}
	// Counted once over all works: per work, finding when it was last
	// watched read every progress row, as none is indexed by episode.
	rows, err := s.db.QueryContext(ctx, `WITH
			failed AS (SELECT e.work_id, COUNT(*) AS n FROM analysis_failures f
				JOIN episodes e ON e.id = f.episode_id GROUP BY e.work_id),
			watched AS (SELECT e.work_id, MAX(p.updated_at) AS at FROM watch_progress p
				JOIN episodes e ON e.id = p.episode_id GROUP BY e.work_id)
		SELECT w.id, w.title, w.original_title, w.air_date, w.folder, w.custom_title, w.r18,
			w.total_episodes, w.has_poster, w.images_at, w.created_at, coalesce(failed.n, 0), watched.at
		FROM works w LEFT JOIN failed ON failed.work_id = w.id LEFT JOIN watched ON watched.work_id = w.id
		ORDER BY w.created_at DESC, w.id DESC`)
	if err != nil {
		return nil, err
	}
	var works []WorkSummary
	for rows.Next() {
		var w WorkSummary
		var created int64
		var watched sql.NullInt64
		if err := rows.Scan(&w.ID, &w.Title, &w.OriginalTitle, &w.AirDate, &w.Folder, &w.CustomTitle, &w.R18,
			&w.TotalEpisodes, &w.HasPoster, &w.ImagesAt, &created, &w.Unreadable, &watched); err != nil {
			rows.Close()
			return nil, err
		}
		w.CreatedAt = time.Unix(created, 0)
		if watched.Valid {
			t := time.UnixMilli(watched.Int64)
			w.LastWatchedAt = &t
		}
		works = append(works, w)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.countFiles(ctx, root, works); err != nil {
		return nil, err
	}
	return works, nil
}

// fileGone reports whether an episode's file is not there. One that is
// there but cannot be read, such as for its permissions, is not gone: its
// analysis fails and counts it as unreadable.
func fileGone(root, path string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(path)))
	return errors.Is(err, fs.ErrNotExist)
}

// countFiles fills in how many of each work's episode files are there and
// their size: one look at each file, which may be on a disk that has to
// spin up, and one query for them all.
func (s *Service) countFiles(ctx context.Context, root string, works []WorkSummary) error {
	byID := make(map[int64]*WorkSummary, len(works))
	for i := range works {
		byID[works[i].ID] = &works[i]
	}
	rows, err := s.db.QueryContext(ctx, `SELECT work_id, path FROM episodes WHERE path IS NOT NULL`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var path string
		if err := rows.Scan(&id, &path); err != nil {
			return err
		}
		w := byID[id]
		if w == nil {
			continue
		}
		w.Episodes++
		// As fileGone: one there but unreadable is not missing.
		fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(path)))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			w.Missing++
		case err == nil:
			w.SizeBytes += fi.Size()
		}
	}
	return rows.Err()
}

// Rename sets the title the work shows. An empty title goes back to the
// one from TMDB or Bangumi, read again soon. The folder keeps its name.
func (s *Service) Rename(ctx context.Context, id int64, title string) error {
	title = strings.TrimSpace(title)
	var res sql.Result
	var err error
	if title == "" {
		res, err = s.db.ExecContext(ctx, `UPDATE works SET custom_title = 0, refreshed_at = 0 WHERE id = ?`, id)
	} else {
		res, err = s.db.ExecContext(ctx, `UPDATE works SET title = ?, custom_title = 1, updated_at = ? WHERE id = ?`,
			title, time.Now().Unix(), id)
	}
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrWorkNotFound
	}
	// The automatic name is read now, so the admin sees it at once; when
	// Bangumi does not answer, the refresh loop tries again.
	if title == "" {
		if err := s.refreshWork(ctx, id); err != nil {
			slog.Warn("automatic name not read", "work", id, "err", err)
			s.wakeRefresh()
		}
	}
	return nil
}

// SetR18 marks a work R18 or not.
func (s *Service) SetR18(ctx context.Context, id int64, r18 bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE works SET r18 = ? WHERE id = ?`, r18, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrWorkNotFound
	}
	return nil
}

func (s *Service) wakeRefresh() {
	select {
	case s.refreshNow <- struct{}{}:
	default:
	}
}

// Refresh reads the work's text and images again from Bangumi and TMDB now.
func (s *Service) Refresh(ctx context.Context, id int64) error {
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM works WHERE id = ?)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrWorkNotFound
	}
	return s.refreshWork(ctx, id)
}

// ErrLibraryUnreachable is returned when the library folder itself cannot be
// read, as when its drive is unplugged: every file would look gone.
var ErrLibraryUnreachable = apperr.New(apperr.Conflict, "library_unreachable")

// ForgetMissing takes the files that are gone off the work's episodes, which
// then show as having no file, like episodes not out yet. Watch progress
// stays, and importing the file again brings the episode back. It returns
// how many episodes it changed.
func (s *Service) ForgetMissing(ctx context.Context, workID int64) (int, error) {
	root, err := s.libRoot(ctx)
	if err != nil {
		return 0, err
	}
	if _, err := os.Stat(root); err != nil {
		return 0, ErrLibraryUnreachable
	}
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM works WHERE id = ?)`, workID).Scan(&exists); err != nil {
		return 0, err
	}
	if !exists {
		return 0, ErrWorkNotFound
	}
	if err := s.Settled(ctx, workID); err != nil {
		return 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, path FROM episodes WHERE work_id = ? AND path IS NOT NULL`, workID)
	if err != nil {
		return 0, err
	}
	type episodeFile struct {
		id   int64
		path string
	}
	var gone []episodeFile
	for rows.Next() {
		var e episodeFile
		if err := rows.Scan(&e.id, &e.path); err != nil {
			rows.Close()
			return 0, err
		}
		if fileGone(root, e.path) {
			gone = append(gone, e)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// An import may have placed a file since the look, at another path or
	// the same one: only a path still gone, and still the episode's, is
	// taken off.
	var forgot []int64
	for _, e := range gone {
		if !fileGone(root, e.path) {
			continue
		}
		dropped, err := dropFile(ctx, tx, e.id, e.path)
		if err != nil {
			return 0, err
		}
		if dropped {
			forgot = append(forgot, e.id)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	for _, id := range forgot {
		_ = os.RemoveAll(s.cacheDir(id))
	}
	// The episodes left are compared again without those forgotten.
	if len(forgot) > 0 {
		if err := s.EnqueueAnalysis(ctx, workID); err != nil {
			slog.Warn("analysis not queued", "work", workID, "err", err)
		}
	}
	return len(forgot), nil
}

// dropFile takes the file at path off episode id, with what was read and
// made from it, unless the episode has another file by now. It reports
// whether it did.
func dropFile(ctx context.Context, tx *sql.Tx, id int64, path string) (bool, error) {
	res, err := tx.ExecContext(ctx, `UPDATE episodes SET path = NULL, size_bytes = 0, storage = NULL,
		source_path = NULL WHERE id = ? AND path = ?`, id, path)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, err
	}
	for _, q := range []string{
		`DELETE FROM episode_subtitles WHERE episode_id = ?`,
		`DELETE FROM analysis_failures WHERE episode_id = ?`,
		// What was read from the file, previews included, goes with it.
		`DELETE FROM episode_media WHERE episode_id = ?`,
		// So do its fingerprints; the episodes beside it are compared again without it.
		`DELETE FROM episode_songs WHERE episode_id = ?`,
		`UPDATE episode_songs SET pending = 1 WHERE episode_id IN
			(SELECT id FROM episodes WHERE work_id = (SELECT work_id FROM episodes WHERE id = ?))`,
	} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return false, err
		}
	}
	return true, nil
}

// EpisodeFile is an episode that has a file.
type EpisodeFile struct {
	ID     int64
	Number float64
	// Path is the file's, in the library, '/'-separated.
	Path string
	Size int64
}

// EpisodeFiles lists the work's episodes that have a file, in order.
func (s *Service) EpisodeFiles(ctx context.Context, workID int64) ([]EpisodeFile, error) {
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM works WHERE id = ?)`, workID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrWorkNotFound
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, number, path, size_bytes FROM episodes
		WHERE work_id = ? AND path IS NOT NULL ORDER BY number`, workID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EpisodeFile
	for rows.Next() {
		var e EpisodeFile
		if err := rows.Scan(&e.ID, &e.Number, &e.Path, &e.Size); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// RemoveEpisodeFile takes one episode's file out of the library: the file
// moves to the library's trash, deleted for good after 30 days, and the
// episode shows as having no file, like one not out yet. Watch progress
// stays, and importing a file for it brings it back. A file an import
// linked from elsewhere stays where it came from.
func (s *Service) RemoveEpisodeFile(ctx context.Context, id int64) error {
	root, err := s.libRoot(ctx)
	if err != nil {
		return err
	}
	var (
		workID int64
		path   sql.NullString
	)
	err = s.db.QueryRowContext(ctx, `SELECT work_id, path FROM episodes WHERE id = ?`, id).Scan(&workID, &path)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !path.Valid) {
		return ErrEpisodeNotFound
	} else if err != nil {
		return err
	}
	if err := s.Settled(ctx, workID); err != nil {
		return err
	}
	// Not while its file is being read for playback.
	unlock := s.lock(id)
	defer unlock()
	subs, err := s.subtitlePaths(ctx, id)
	if err != nil {
		return err
	}
	// The video moves first: one in use stays, with its episode, and the
	// admin can try again. Its subtitle files go along; one still open
	// stays behind, unlisted, as when an import replaces them.
	what := "anime-episode-" + strconv.FormatInt(id, 10) + "-"
	if rel := filepath.FromSlash(path.String); filepath.IsLocal(rel) {
		if _, err := s.toTrash(ctx, filepath.Join(root, rel), what+filepath.Base(rel)); err != nil {
			return err
		}
	}
	for _, p := range subs {
		if rel := filepath.FromSlash(p); filepath.IsLocal(rel) {
			if _, err := s.toTrash(ctx, filepath.Join(root, rel), what+filepath.Base(rel)); err != nil {
				slog.Warn("subtitle file not put away", "episode", id, "err", err)
			}
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := dropFile(ctx, tx, id, path.String); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_ = os.RemoveAll(s.cacheDir(id))
	// The episodes left are compared again without it.
	if err := s.EnqueueAnalysis(ctx, workID); err != nil {
		slog.Warn("analysis not queued", "work", workID, "err", err)
	}
	return nil
}

// subtitlePaths lists the subtitle files recorded for an episode, relative
// to the library folder.
func (s *Service) subtitlePaths(ctx context.Context, id int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path FROM episode_subtitles WHERE episode_id = ?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// RemoveWork takes the work out of the library: its episodes, everyone's
// progress and what was made from its files. With deleteFiles its files
// move to the library's trash, deleted for good after 30 days, with its
// folder unless something else was put in it; otherwise the folder stays
// and shows up to be sorted again. Files an import linked
// from elsewhere stay where they came from.
func (s *Service) RemoveWork(ctx context.Context, id int64, deleteFiles bool) error {
	root, err := s.libRoot(ctx)
	if err != nil {
		return err
	}
	var folder string
	err = s.db.QueryRowContext(ctx, `SELECT folder FROM works WHERE id = ?`, id).Scan(&folder)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrWorkNotFound
	} else if err != nil {
		return err
	}
	if err := s.Settled(ctx, id); err != nil {
		return err
	}
	var episodes []int64
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM episodes WHERE work_id = ?`, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var e int64
		if err := rows.Scan(&e); err != nil {
			rows.Close()
			return err
		}
		episodes = append(episodes, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	// The folder moves first: when a file in it is in use, the work stays
	// whole and the admin can try again.
	if deleteFiles && folder != "" && filepath.IsLocal(folder) {
		st, err := s.lib.Status(ctx)
		if err != nil {
			return err
		}
		own, err := s.workFiles(ctx, root, id)
		if err != nil {
			return err
		}
		if err := library.TrashOwn(filepath.Join(root, folder), own, st.Trash("anime-"+strconv.FormatInt(id, 10))); err != nil {
			return err
		}
	}
	// Its share links and finished imports go with the row (migration 0037).
	if _, err := s.db.ExecContext(ctx, `DELETE FROM works WHERE id = ?`, id); err != nil {
		return err
	}
	// What was made from the files is only a cache: failing to clear it
	// leaves files nobody reads.
	for _, e := range episodes {
		unlock := s.lock(e)
		_ = os.RemoveAll(s.cacheDir(e))
		unlock()
	}
	_ = os.Remove(s.posterPath(id))
	_ = os.Remove(s.smallPosterPath(id))
	_ = os.Remove(s.backdropPath(id))
	return nil
}

// workFiles lists the work's files, its videos and subtitles, as full paths.
func (s *Service) workFiles(ctx context.Context, root string, id int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path FROM episodes WHERE work_id = ? AND path IS NOT NULL
		UNION ALL SELECT t.path FROM episode_subtitles t JOIN episodes e ON e.id = t.episode_id WHERE e.work_id = ?`, id, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, filepath.Join(root, filepath.FromSlash(p)))
	}
	return out, rows.Err()
}

// toTrash moves what was removed, a work's folder or a replaced file, into
// the library's trash, where the resource cleanup deletes it after 30 days,
// and says where it went: "" when nothing was there.
func (s *Service) toTrash(ctx context.Context, path, what string) (string, error) {
	st, err := s.lib.Status(ctx)
	if err != nil {
		return "", err
	}
	trash := st.Trash(what)
	if err := os.MkdirAll(filepath.Dir(trash), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(path, trash); errors.Is(err, fs.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", place.InUse(err)
	}
	return trash, nil
}

// Reanalyze reads the work's files again, those that failed before too,
// in a background job. Subtitle files put beside an episode's video since
// it was imported are taken up now.
func (s *Service) Reanalyze(ctx context.Context, id int64) error {
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM works WHERE id = ?)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrWorkNotFound
	}
	if s.tools() == nil {
		return media.ErrNoFFmpeg
	}
	if err := s.findSubtitles(ctx, id); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM analysis_failures
		WHERE episode_id IN (SELECT id FROM episodes WHERE work_id = ?)`, id); err != nil {
		return err
	}
	// Its episodes are compared again, for the openings and endings, and
	// those whose sound could not be read are listened to again.
	if _, err := s.db.ExecContext(ctx, `UPDATE episode_songs SET pending = 1,
			file_size = CASE WHEN length(head) = 0 THEN -1 ELSE file_size END
		WHERE episode_id IN (SELECT id FROM episodes WHERE work_id = ?)`, id); err != nil {
		return err
	}
	return s.EnqueueAnalysis(ctx, id)
}

// findSubtitles sets each episode's subtitles to the subtitle files beside
// its video that are named after it ("<video>.sc.ass"), as import names
// them.
func (s *Service) findSubtitles(ctx context.Context, workID int64) error {
	root, err := s.libRoot(ctx)
	if err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, path FROM episodes WHERE work_id = ? AND path IS NOT NULL`, workID)
	if err != nil {
		return err
	}
	type episode struct {
		id   int64
		path string
	}
	var eps []episode
	for rows.Next() {
		var e episode
		if err := rows.Scan(&e.id, &e.path); err != nil {
			rows.Close()
			return err
		}
		eps = append(eps, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, e := range eps {
		video := filepath.Join(root, filepath.FromSlash(e.path))
		entries, err := os.ReadDir(filepath.Dir(video))
		if err != nil {
			continue // the folder is gone: the episode shows as missing
		}
		var subs []string
		for _, en := range entries {
			if p := filepath.Join(filepath.Dir(video), en.Name()); !en.IsDir() && IsSubtitle(p) {
				subs = append(subs, p)
			}
		}
		subs = matchSubtitles(video, 0, subs, false)
		if err := s.setSubtitles(ctx, e.id, root, subs); err != nil {
			return err
		}
	}
	return nil
}

// setSubtitles replaces an episode's subtitles with files under root.
func (s *Service) setSubtitles(ctx context.Context, episodeID int64, root string, subs []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM episode_subtitles WHERE episode_id = ?`, episodeID); err != nil {
		return err
	}
	for i, sub := range subs {
		rel, err := filepath.Rel(root, sub)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO episode_subtitles (episode_id, position, path) VALUES (?, ?, ?)`,
			episodeID, i, filepath.ToSlash(rel)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// watchingWindow is how recent a saved position must be to count as
// watching now: players save every ten seconds while playing.
const watchingWindow = time.Minute

// Watching is one person watching an episode now.
type Watching struct {
	UserID    int64
	UserName  string
	WorkID    int64
	WorkTitle string
	Number    float64
	Position  float64
	Duration  float64
}

// WatchingNow lists who is watching what, latest first. An episode counts
// as finished in its last minute or so, while the viewer is still on the
// credits, so finished rows count too.
func (s *Service) WatchingNow(ctx context.Context) ([]Watching, error) {
	since := time.Now().Add(-watchingWindow).UnixMilli()
	rows, err := s.db.QueryContext(ctx, `SELECT u.id, u.display_name, w.id, w.title, e.number,
			p.position_seconds, p.duration_seconds
		FROM watch_progress p
		JOIN users u ON u.id = p.user_id
		JOIN episodes e ON e.id = p.episode_id
		JOIN works w ON w.id = e.work_id
		WHERE p.updated_at >= ?
		ORDER BY p.updated_at DESC`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Watching{}
	for rows.Next() {
		var w Watching
		if err := rows.Scan(&w.UserID, &w.UserName, &w.WorkID, &w.WorkTitle, &w.Number, &w.Position, &w.Duration); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// Settled returns jobs.ErrImporting while an import is still placing files
// into work id: its folder and files must stay where they are until then.
func (s *Service) Settled(ctx context.Context, id int64) error {
	return s.jobs.Idle(ctx, importJobKind, "workId", id)
}
