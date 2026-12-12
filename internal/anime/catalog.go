package anime

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/textfold"
)

// WorkCard is a work as the shelf shows it.
type WorkCard struct {
	ID      int64
	Title   string
	AirDate string
	// Season is the broadcast season by its first month, e.g. "2023-10";
	// "" if unknown.
	Season      string
	HasPoster   bool
	HasBackdrop bool
	// ImagesAt changes when the poster or backdrop does.
	ImagesAt int64
	// Available counts episodes with a file; Total is Bangumi's count.
	Available int
	Total     int
}

// Shelf is the works of one broadcast season.
type Shelf struct {
	// Key is the season ("2023-10"), which sorts shelves newest first; ""
	// for unknown dates.
	Key   string
	Works []ShelfWork
}

// ShelfWork is a work on a shelf with how far the user is through it.
type ShelfWork struct {
	WorkCard
	// Watched counts the episodes with a file the user has finished;
	// Started is true once they have begun any of them.
	Watched int
	Started bool
}

// EpisodeRef names an episode briefly.
type EpisodeRef struct {
	ID     int64
	Number float64
	Title  string
	// Thumbnail is true once a still from the episode has been made.
	Thumbnail bool
}

const hasThumbnail = `EXISTS (SELECT 1 FROM episode_media m WHERE m.episode_id = e.id AND m.has_thumbnail = 1)`

// ContinueItem is a place a user can pick up from.
type ContinueItem struct {
	Work     WorkCard
	Episode  EpisodeRef
	Position float64
	Duration float64
}

// Home is the bookshelf page.
type Home struct {
	Continue []ContinueItem
	// Recent is the works that got episodes lately, newest first. It is
	// empty while everything in the library is that new.
	Recent  []RecentWork
	Shelves []Shelf
}

// RecentWork is a work with episodes added lately.
type RecentWork struct {
	Work WorkCard
	// NewEpisodes is how many of its episodes were added in that time.
	NewEpisodes int
}

// recentDays is how far back the home page looks for new episodes, and
// recentMax how many works it shows.
const (
	recentDays = 14
	recentMax  = 12
)

// Episode is an episode with the user's progress on it.
type Episode struct {
	ID              int64
	Number          float64
	Title           string
	AirDate         string
	DurationSeconds int
	Available       bool
	// Format is the file extension without the dot, e.g. "mp4".
	Format    string
	SizeBytes int64
	// Width and Height are the picture size once the file has been probed.
	Width, Height int
	Thumbnail     bool
	Position      float64
	Duration      float64
	Finished      bool
}

// WorkDetail is the work page.
type WorkDetail struct {
	WorkCard
	OriginalTitle string
	Summary       string
	Episodes      []Episode
	// Next is the episode the play button starts; Resume is true when the
	// user is part-way through it or has watched earlier ones.
	Next   *EpisodeRef
	Resume bool
}

const cardColumns = `w.id, w.title, w.air_date, w.has_poster, w.backdrop_file != '', w.images_at, w.total_episodes,
	(SELECT COUNT(*) FROM episodes e WHERE e.work_id = w.id AND e.path IS NOT NULL)`

func scanCard(s interface{ Scan(...any) error }) (WorkCard, error) {
	var c WorkCard
	err := s.Scan(&c.ID, &c.Title, &c.AirDate, &c.HasPoster, &c.HasBackdrop, &c.ImagesAt, &c.Total, &c.Available)
	c.Season = season(c.AirDate)
	return c, err
}

// Home lists where userID left off and every work with at least one file,
// grouped by broadcast season.
func (s *Service) Home(ctx context.Context, userID int64) (*Home, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+cardColumns+` FROM works w
		WHERE EXISTS (SELECT 1 FROM episodes e WHERE e.work_id = w.id AND e.path IS NOT NULL)
		ORDER BY w.air_date DESC, w.title`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cards := map[int64]WorkCard{}
	var order []int64
	for rows.Next() {
		c, err := scanCard(rows)
		if err != nil {
			return nil, err
		}
		cards[c.ID] = c
		order = append(order, c.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	seen, err := s.watchedByWork(ctx, userID)
	if err != nil {
		return nil, err
	}
	shelves := map[string]*Shelf{}
	for _, id := range order {
		c := cards[id]
		sh := shelves[c.Season]
		if sh == nil {
			sh = &Shelf{Key: c.Season}
			shelves[c.Season] = sh
		}
		p, started := seen[id]
		sh.Works = append(sh.Works, ShelfWork{WorkCard: c, Watched: p, Started: started})
	}
	h := &Home{}
	for _, sh := range shelves {
		h.Shelves = append(h.Shelves, *sh)
	}
	sort.Slice(h.Shelves, func(i, j int) bool {
		a, b := h.Shelves[i].Key, h.Shelves[j].Key
		if a == "" || b == "" {
			return b == "" && a != ""
		}
		return a > b
	})

	if h.Recent, err = s.recent(ctx, cards); err != nil {
		return nil, err
	}
	h.Continue, err = s.continueWatching(ctx, userID, cards)
	return h, err
}

// watchedByWork counts, per work the user has begun, the episodes with a
// file they have finished.
func (s *Service) watchedByWork(ctx context.Context, userID int64) (map[int64]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT e.work_id, SUM(p.finished) FROM watch_progress p
		JOIN episodes e ON e.id = p.episode_id
		WHERE p.user_id = ? AND e.path IS NOT NULL
		GROUP BY e.work_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// Find finds up to limit works with a file whose title or original title
// contains q, as textfold compares them, the newest first.
func (s *Service) Find(ctx context.Context, q string, limit int) ([]WorkCard, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT w.original_title, `+cardColumns+` FROM works w
		WHERE EXISTS (SELECT 1 FROM episodes e WHERE e.work_id = w.id AND e.path IS NOT NULL)
		ORDER BY w.air_date DESC, w.title`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WorkCard{}
	for rows.Next() && len(out) < limit {
		var original string
		c, err := scanCard(prefixed{rows, &original})
		if err != nil {
			return nil, err
		}
		if textfold.Contains(c.Title, q) || textfold.Contains(original, q) {
			out = append(out, c)
		}
	}
	return out, rows.Err()
}

// Matching returns the ids of every work whose title, original title or
// folder contains q, as textfold compares them, for the admin's list.
func (s *Service) Matching(ctx context.Context, q string) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, original_title, folder FROM works`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var (
			id                      int64
			title, original, folder string
		)
		if err := rows.Scan(&id, &title, &original, &folder); err != nil {
			return nil, err
		}
		if textfold.Contains(title, q) || textfold.Contains(original, q) || textfold.Contains(folder, q) {
			ids = append(ids, id)
		}
	}
	return ids, rows.Err()
}

// prefixed scans one extra column before the ones scanCard reads.
type prefixed struct {
	rows  interface{ Scan(...any) error }
	first any
}

func (p prefixed) Scan(dest ...any) error { return p.rows.Scan(append([]any{p.first}, dest...)...) }

// season groups an air date into the quarter it belongs to, named by its
// first month ("2023-10"); "" when the date is unknown. Shows that start in
// the last days of a quarter are counted in the next one, as Bangumi does
// ("2023-09-29" is a 2023-10 show).
func season(airDate string) string {
	t, err := time.Parse("2006-01-02", airDate)
	if err != nil {
		return ""
	}
	if t.Day() >= 20 && int(t.Month())%3 == 0 {
		t = t.AddDate(0, 0, 15)
	}
	q := (int(t.Month()) - 1) / 3
	return strconv.Itoa(t.Year()) + "-" + pad2(q*3+1)
}

// recent lists the works that got episodes in the last recentDays.
func (s *Service) recent(ctx context.Context, cards map[int64]WorkCard) ([]RecentWork, error) {
	since := time.Now().AddDate(0, 0, -recentDays).Unix()
	rows, err := s.db.QueryContext(ctx, `SELECT work_id, COUNT(*) FROM episodes
		WHERE path IS NOT NULL AND added_at >= ? GROUP BY work_id ORDER BY MAX(added_at) DESC, work_id`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RecentWork
	for rows.Next() {
		var r RecentWork
		var id int64
		if err := rows.Scan(&id, &r.NewEpisodes); err != nil {
			return nil, err
		}
		r.Work = cards[id]
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// A library that is all new has nothing to point out.
	var first sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `SELECT MIN(added_at) FROM episodes WHERE path IS NOT NULL`).Scan(&first); err != nil {
		return nil, err
	}
	if !first.Valid || first.Int64 >= since {
		return nil, nil
	}
	return out[:min(len(out), recentMax)], nil
}

// continueWatching takes the user's latest episode in each work: if it is
// unfinished they resume it, otherwise they start the next one with a file.
func (s *Service) continueWatching(ctx context.Context, userID int64, cards map[int64]WorkCard) ([]ContinueItem, error) {
	hidden := map[int64]int64{}
	rows, err := s.db.QueryContext(ctx, `SELECT work_id, hidden_at FROM continue_hidden WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var work, at int64
		if err := rows.Scan(&work, &at); err != nil {
			rows.Close()
			return nil, err
		}
		hidden[work] = at
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.db.QueryContext(ctx, `SELECT e.work_id, e.id, e.number, e.title, `+hasThumbnail+`,
		p.position_seconds, p.duration_seconds, p.finished, p.updated_at FROM watch_progress p
		JOIN episodes e ON e.id = p.episode_id WHERE p.user_id = ? ORDER BY p.updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	type latest struct {
		workID   int64
		ep       EpisodeRef
		pos, dur float64
		finished bool
		at       int64
	}
	var order []latest
	seen := map[int64]bool{}
	for rows.Next() {
		var l latest
		if err := rows.Scan(&l.workID, &l.ep.ID, &l.ep.Number, &l.ep.Title, &l.ep.Thumbnail, &l.pos, &l.dur, &l.finished, &l.at); err != nil {
			rows.Close()
			return nil, err
		}
		if !seen[l.workID] {
			seen[l.workID] = true
			// Taken out and not watched since.
			if at, ok := hidden[l.workID]; !ok || l.at > at {
				order = append(order, l)
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var items []ContinueItem
	for _, l := range order {
		card, ok := cards[l.workID]
		if !ok {
			continue
		}
		if !l.finished {
			items = append(items, ContinueItem{Work: card, Episode: l.ep, Position: l.pos, Duration: l.dur})
		} else {
			next, err := s.nextAvailable(ctx, userID, l.workID, l.ep.Number)
			if err != nil {
				return nil, err
			}
			if next != nil {
				items = append(items, ContinueItem{Work: card, Episode: *next})
			}
		}
		if len(items) == 12 {
			break
		}
	}
	return items, nil
}

// HideFromContinue takes a work out of the user's continue watching until
// they watch it again. Their progress stays.
func (s *Service) HideFromContinue(ctx context.Context, userID, workID int64) error {
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM works WHERE id = ?)`, workID).
		Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrWorkNotFound
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO continue_hidden (user_id, work_id, hidden_at) VALUES (?, ?, ?)
		ON CONFLICT (user_id, work_id) DO UPDATE SET hidden_at = excluded.hidden_at`,
		userID, workID, time.Now().UnixMilli())
	return err
}

// nextAvailable is the first episode after number that has a file and that
// the user has not finished.
func (s *Service) nextAvailable(ctx context.Context, userID, workID int64, after float64) (*EpisodeRef, error) {
	var e EpisodeRef
	err := s.db.QueryRowContext(ctx, `SELECT e.id, e.number, e.title, `+hasThumbnail+` FROM episodes e
		LEFT JOIN watch_progress p ON p.episode_id = e.id AND p.user_id = ?
		WHERE e.work_id = ? AND e.number > ? AND e.path IS NOT NULL AND COALESCE(p.finished, 0) = 0
		ORDER BY e.number LIMIT 1`, userID, workID, after).Scan(&e.ID, &e.Number, &e.Title, &e.Thumbnail)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &e, err
}

// Work returns a work with every episode and userID's progress.
func (s *Service) Work(ctx context.Context, id, userID int64) (*WorkDetail, error) {
	var d WorkDetail
	row := s.db.QueryRowContext(ctx, `SELECT `+cardColumns+`, w.original_title, w.summary
		FROM works w WHERE w.id = ?`, id)
	err := row.Scan(&d.ID, &d.Title, &d.AirDate, &d.HasPoster, &d.HasBackdrop, &d.ImagesAt, &d.Total, &d.Available,
		&d.OriginalTitle, &d.Summary)
	d.Season = season(d.AirDate)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWorkNotFound
	}
	if err != nil {
		return nil, err
	}

	// A probed file's own length and picture size replace the listed length.
	rows, err := s.db.QueryContext(ctx, `SELECT e.id, e.number, e.title, e.air_date,
		COALESCE(CAST(ROUND(json_extract(m.info, '$.duration')) AS INTEGER), e.duration_seconds),
		COALESCE(json_extract(m.info, '$.video.width'), 0), COALESCE(json_extract(m.info, '$.video.height'), 0),
		e.path, e.size_bytes, COALESCE(m.has_thumbnail, 0), p.position_seconds, p.duration_seconds, p.finished, p.updated_at
		FROM episodes e LEFT JOIN watch_progress p ON p.episode_id = e.id AND p.user_id = ?
		LEFT JOIN episode_media m ON m.episode_id = e.id AND e.path IS NOT NULL
		WHERE e.work_id = ? ORDER BY e.number`, userID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var (
		latestAt  int64
		latestIdx = -1
	)
	for rows.Next() {
		var (
			e        Episode
			path     sql.NullString
			pos, dur sql.NullFloat64
			finished sql.NullBool
			updated  sql.NullInt64
		)
		if err := rows.Scan(&e.ID, &e.Number, &e.Title, &e.AirDate, &e.DurationSeconds, &e.Width, &e.Height,
			&path, &e.SizeBytes, &e.Thumbnail, &pos, &dur, &finished, &updated); err != nil {
			return nil, err
		}
		if path.Valid {
			e.Available = true
			e.Format = strings.TrimPrefix(strings.ToLower(filepath.Ext(path.String)), ".")
		}
		e.Position, e.Duration, e.Finished = pos.Float64, dur.Float64, finished.Bool
		if updated.Valid && updated.Int64 >= latestAt {
			latestAt, latestIdx = updated.Int64, len(d.Episodes)
		}
		d.Episodes = append(d.Episodes, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Pick up after the episode watched most recently; with no history,
	// start at the first episode that has a file.
	start := 0
	if latestIdx >= 0 {
		start = latestIdx
		if d.Episodes[latestIdx].Finished {
			start++
		}
		d.Resume = true
	}
	for i := start; i < len(d.Episodes); i++ {
		if e := d.Episodes[i]; e.Available && !(i > start && e.Finished) {
			d.Next = &EpisodeRef{ID: e.ID, Number: e.Number, Title: e.Title, Thumbnail: e.Thumbnail}
			break
		}
	}
	if d.Next == nil {
		d.Resume = false
		for _, e := range d.Episodes {
			if e.Available {
				d.Next = &EpisodeRef{ID: e.ID, Number: e.Number, Title: e.Title, Thumbnail: e.Thumbnail}
				break
			}
		}
	}
	return &d, nil
}

// EpisodeOf gives the title of an episode's work and its number, e.g. "3"
// or "6.5".
func (s *Service) EpisodeOf(ctx context.Context, episodeID int64) (title, number string, err error) {
	var n float64
	err = s.db.QueryRowContext(ctx, `SELECT w.title, e.number FROM episodes e JOIN works w ON w.id = e.work_id
		WHERE e.id = ?`, episodeID).Scan(&title, &n)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrEpisodeNotFound
	}
	return title, strconv.FormatFloat(n, 'f', -1, 64), err
}

// EpisodeFile returns the absolute path of an episode's video, checking
// that it is still there.
func (s *Service) EpisodeFile(ctx context.Context, episodeID int64) (string, error) {
	var path sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT path FROM episodes WHERE id = ?`, episodeID).Scan(&path)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !path.Valid) {
		return "", ErrEpisodeNotFound
	}
	if err != nil {
		return "", err
	}
	root, err := s.animeRoot(ctx)
	if err != nil {
		return "", err
	}
	abs := filepath.Join(root, filepath.FromSlash(path.String))
	if _, err := os.Stat(abs); err != nil {
		return "", ErrFileMissing
	}
	return abs, nil
}

// SaveProgress records how far userID got. An episode counts as finished
// in its last 90 seconds (its last tenth, if that is shorter), where the
// ending credits usually are.
func (s *Service) SaveProgress(ctx context.Context, userID, episodeID int64, position, duration float64) error {
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM episodes WHERE id = ? AND path IS NOT NULL)`,
		episodeID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrEpisodeNotFound
	}
	position = max(0, min(position, duration))
	finished := duration > 0 && duration-position <= min(duration*0.1, 90)
	_, err := s.db.ExecContext(ctx, `INSERT INTO watch_progress
		(user_id, episode_id, position_seconds, duration_seconds, finished, updated_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, episode_id) DO UPDATE SET position_seconds = excluded.position_seconds,
			duration_seconds = excluded.duration_seconds, finished = excluded.finished, updated_at = excluded.updated_at`,
		userID, episodeID, position, duration, finished, time.Now().UnixMilli())
	return err
}

// MarkWatched marks an episode watched, or not yet watched, without
// playing it. With earlier, the work's episodes before it that have a file
// are marked too, for a show partly seen elsewhere.
func (s *Service) MarkWatched(ctx context.Context, userID, episodeID int64, watched, earlier bool) error {
	var workID int64
	var number float64
	err := s.db.QueryRowContext(ctx, `SELECT work_id, number FROM episodes WHERE id = ? AND path IS NOT NULL`, episodeID).
		Scan(&workID, &number)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrEpisodeNotFound
	}
	if err != nil {
		return err
	}
	which := `id = ?`
	args := []any{episodeID}
	if earlier {
		which = `work_id = ? AND number <= ? AND path IS NOT NULL`
		args = []any{workID, number}
	}
	if !watched {
		_, err = s.db.ExecContext(ctx, `DELETE FROM watch_progress WHERE user_id = ? AND episode_id IN
			(SELECT id FROM episodes WHERE `+which+`)`, append([]any{userID}, args...)...)
		return err
	}
	// Watched to the end: the player starts it over, and the next episode
	// is the one to continue with. The episode asked for is saved last, so
	// it is the latest in the work.
	mark := func(which string, at int64, args ...any) error {
		_, err := s.db.ExecContext(ctx, `INSERT INTO watch_progress
			(user_id, episode_id, position_seconds, duration_seconds, finished, updated_at)
			SELECT ?, id, duration_seconds, duration_seconds, 1, ? FROM episodes WHERE `+which+`
			ON CONFLICT (user_id, episode_id) DO UPDATE SET position_seconds = excluded.duration_seconds,
				duration_seconds = excluded.duration_seconds, finished = 1, updated_at = excluded.updated_at`,
			append([]any{userID, at}, args...)...)
		return err
	}
	now := time.Now().UnixMilli()
	if earlier {
		if err := mark(which, now-1, args...); err != nil {
			return err
		}
	}
	return mark(`id = ?`, now, episodeID)
}
