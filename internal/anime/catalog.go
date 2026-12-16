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

	"github.com/aaronlin0122/hako/internal/library"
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
	R18       bool
	// AddedAt is the Unix time its latest episode file came in.
	AddedAt int64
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
	ID     int64
	Number float64
	Title  string
	// Summary says what happens in it, in Chinese; often empty.
	Summary         string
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
	(SELECT COUNT(*) FROM episodes e WHERE e.work_id = w.id AND e.path IS NOT NULL), w.r18,
	(SELECT COALESCE(MAX(e.added_at), 0) FROM episodes e WHERE e.work_id = w.id AND e.path IS NOT NULL)`

// shown keeps works marked R18 out unless the first parameter, whether the
// user may see them, is true.
const shown = `(? OR w.r18 = 0)`

func scanCard(s interface{ Scan(...any) error }) (WorkCard, error) {
	var c WorkCard
	err := s.Scan(&c.ID, &c.Title, &c.AirDate, &c.HasPoster, &c.HasBackdrop, &c.ImagesAt, &c.Total, &c.Available, &c.R18, &c.AddedAt)
	c.Season = season(c.AirDate)
	return c, err
}

// Home lists where userID left off and every work with at least one file,
// grouped by broadcast season; works marked R18 only if r18.
func (s *Service) Home(ctx context.Context, userID int64, r18 bool) (*Home, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+cardColumns+` FROM works w
		WHERE EXISTS (SELECT 1 FROM episodes e WHERE e.work_id = w.id AND e.path IS NOT NULL) AND `+shown+`
		ORDER BY w.air_date DESC, w.title`, r18)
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
// contains q, as textfold compares them, the newest first; works marked R18
// only if r18.
func (s *Service) Find(ctx context.Context, q string, limit int, r18 bool) ([]WorkCard, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT w.original_title, `+cardColumns+` FROM works w
		WHERE EXISTS (SELECT 1 FROM episodes e WHERE e.work_id = w.id AND e.path IS NOT NULL) AND `+shown+`
		ORDER BY w.air_date DESC, w.title`, r18)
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
		var ok bool
		if r.Work, ok = cards[id]; ok {
			out = append(out, r)
		}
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

// continueWatching offers, for each work the user watched lately, where
// they pick up, by upNext, as the work's page does.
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

	rows, err = s.db.QueryContext(ctx, `SELECT e.work_id, MAX(p.updated_at) FROM watch_progress p
		JOIN episodes e ON e.id = p.episode_id WHERE p.user_id = ? GROUP BY e.work_id ORDER BY 2 DESC`, userID)
	if err != nil {
		return nil, err
	}
	var order []int64
	for rows.Next() {
		var work, at int64
		if err := rows.Scan(&work, &at); err != nil {
			rows.Close()
			return nil, err
		}
		// Taken out and not watched since.
		_, shown := cards[work]
		if hiddenAt, ok := hidden[work]; shown && (!ok || at > hiddenAt) {
			order = append(order, work)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var items []ContinueItem
	for _, work := range order {
		eps, err := s.watched(ctx, userID, work)
		if err != nil {
			return nil, err
		}
		if i := upNext(eps, latest(eps)); i >= 0 {
			e := eps[i]
			item := ContinueItem{Work: cards[work], Episode: e.ref}
			if !e.ended() {
				item.Position, item.Duration = e.position, e.duration
			}
			items = append(items, item)
		}
		if len(items) == 12 {
			break
		}
	}
	return items, nil
}

// watchedEpisode is an episode with how far a user got.
type watchedEpisode struct {
	ref                EpisodeRef
	available          bool
	position, duration float64
	finished           bool
	// at is when they last watched it, in Unix milliseconds; 0 if never.
	at int64
}

// ended reports whether the place to go on from in e is its end: not
// watched, or watched, perhaps again, to the end.
func (e watchedEpisode) ended() bool { return e.at > 0 && atEnd(e.position, e.duration) }

// watched lists the work's episodes in order with how far userID got.
func (s *Service) watched(ctx context.Context, userID, workID int64) ([]watchedEpisode, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT e.id, e.number, e.title, `+hasThumbnail+`, e.path IS NOT NULL,
		COALESCE(p.position_seconds, 0), COALESCE(p.duration_seconds, 0), COALESCE(p.finished, 0),
		COALESCE(p.updated_at, 0)
		FROM episodes e LEFT JOIN watch_progress p ON p.episode_id = e.id AND p.user_id = ?
		WHERE e.work_id = ? ORDER BY e.number`, userID, workID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var eps []watchedEpisode
	for rows.Next() {
		var e watchedEpisode
		if err := rows.Scan(&e.ref.ID, &e.ref.Number, &e.ref.Title, &e.ref.Thumbnail, &e.available,
			&e.position, &e.duration, &e.finished, &e.at); err != nil {
			return nil, err
		}
		eps = append(eps, e)
	}
	return eps, rows.Err()
}

// latest is the episode watched most recently, the later of two watched
// at once (marked with those before it); -1 if none was.
func latest(eps []watchedEpisode) int {
	at, idx := int64(0), -1
	for i, e := range eps {
		if e.at > 0 && e.at >= at {
			at, idx = e.at, i
		}
	}
	return idx
}

// upNext is where a viewer picks up after the episode watched last: that
// one if they stopped before its end and it still has a file, else the
// first unfinished
// one with a file after it (one watched earlier, out of order, is passed
// over), else, watching it all again, the next one with a file; -1 if
// none is, or none was watched.
func upNext(eps []watchedEpisode, last int) int {
	if last < 0 {
		return -1
	}
	if e := eps[last]; e.available && !e.ended() {
		return last
	}
	again := -1
	for i := last + 1; i < len(eps); i++ {
		if !eps[i].available {
			continue
		}
		if !eps[i].finished {
			return i
		}
		if again < 0 {
			again = i
		}
	}
	return again
}

// HistoryItem is an episode the user watched some of.
type HistoryItem struct {
	Work     WorkCard
	Episode  EpisodeRef
	Position float64
	Duration float64
	Finished bool
	// At is when they last watched it, in Unix milliseconds.
	At int64
}

// historyMax is how many episodes History lists.
const historyMax = 30

// History lists the episodes userID watched lately that can still be
// played, the latest first, of works marked R18 only if r18. An episode marked watched by hand counts as of
// when it was marked; marked together with the ones before it, it stands
// for them all, as they were seen elsewhere.
func (s *Service) History(ctx context.Context, userID int64, r18 bool) ([]HistoryItem, error) {
	// MarkWatched stamps the episodes before the one marked a millisecond
	// earlier than it, all at the same time.
	rows, err := s.db.QueryContext(ctx, `SELECT `+cardColumns+`, e.id, e.number, e.title, `+hasThumbnail+`,
		p.position_seconds, p.duration_seconds, p.finished, p.updated_at FROM watch_progress p
		JOIN episodes e ON e.id = p.episode_id JOIN works w ON w.id = e.work_id
		WHERE p.user_id = ? AND e.path IS NOT NULL AND `+shown+` AND NOT EXISTS (SELECT 1 FROM watch_progress q
			JOIN episodes later ON later.id = q.episode_id WHERE q.user_id = p.user_id
			AND later.work_id = e.work_id AND later.number > e.number AND q.updated_at IN (p.updated_at, p.updated_at + 1))
		ORDER BY p.updated_at DESC, e.number DESC LIMIT ?`, userID, r18, historyMax)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []HistoryItem{}
	for rows.Next() {
		var h HistoryItem
		c := &h.Work
		if err := rows.Scan(&c.ID, &c.Title, &c.AirDate, &c.HasPoster, &c.HasBackdrop, &c.ImagesAt, &c.Total,
			&c.Available, &c.R18, &c.AddedAt, &h.Episode.ID, &h.Episode.Number, &h.Episode.Title, &h.Episode.Thumbnail,
			&h.Position, &h.Duration, &h.Finished, &h.At); err != nil {
			return nil, err
		}
		c.Season = season(c.AirDate)
		items = append(items, h)
	}
	return items, rows.Err()
}

// Work returns a work with every episode and userID's progress.
func (s *Service) Work(ctx context.Context, id, userID int64) (*WorkDetail, error) {
	var d WorkDetail
	row := s.db.QueryRowContext(ctx, `SELECT `+cardColumns+`, w.original_title, w.summary
		FROM works w WHERE w.id = ?`, id)
	err := row.Scan(&d.ID, &d.Title, &d.AirDate, &d.HasPoster, &d.HasBackdrop, &d.ImagesAt, &d.Total, &d.Available,
		&d.R18, &d.AddedAt, &d.OriginalTitle, &d.Summary)
	d.Season = season(d.AirDate)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWorkNotFound
	}
	if err != nil {
		return nil, err
	}

	// A probed file's own length and picture size replace the listed length.
	rows, err := s.db.QueryContext(ctx, `SELECT e.id, e.number, e.title, e.summary, e.air_date,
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
	var progress []watchedEpisode
	for rows.Next() {
		var (
			e        Episode
			path     sql.NullString
			pos, dur sql.NullFloat64
			finished sql.NullBool
			updated  sql.NullInt64
		)
		if err := rows.Scan(&e.ID, &e.Number, &e.Title, &e.Summary, &e.AirDate, &e.DurationSeconds, &e.Width, &e.Height,
			&path, &e.SizeBytes, &e.Thumbnail, &pos, &dur, &finished, &updated); err != nil {
			return nil, err
		}
		if path.Valid {
			e.Available = true
			e.Format = strings.TrimPrefix(strings.ToLower(filepath.Ext(path.String)), ".")
		}
		e.Position, e.Duration, e.Finished = pos.Float64, dur.Float64, finished.Bool
		d.Episodes = append(d.Episodes, e)
		progress = append(progress, watchedEpisode{available: e.Available, position: e.Position, duration: e.Duration,
			finished: e.Finished, at: updated.Int64})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Pick up where continue watching does; with no history, or all of it
	// watched, start at the first episode that has a file.
	if i := upNext(progress, latest(progress)); i >= 0 {
		e := d.Episodes[i]
		d.Next = &EpisodeRef{ID: e.ID, Number: e.Number, Title: e.Title, Thumbnail: e.Thumbnail}
		d.Resume = true
	} else {
		for _, e := range d.Episodes {
			if e.Available {
				d.Next = &EpisodeRef{ID: e.ID, Number: e.Number, Title: e.Title, Thumbnail: e.Thumbnail}
				break
			}
		}
	}
	return &d, nil
}

// R18 reports whether a work is marked R18, by its id or, if workID is 0,
// by one of its episodes'.
func (s *Service) R18(ctx context.Context, workID, episodeID int64) (bool, error) {
	var r18 bool
	var err error
	if workID != 0 {
		err = s.db.QueryRowContext(ctx, `SELECT r18 FROM works WHERE id = ?`, workID).Scan(&r18)
	} else {
		err = s.db.QueryRowContext(ctx, `SELECT w.r18 FROM episodes e JOIN works w ON w.id = e.work_id
			WHERE e.id = ?`, episodeID).Scan(&r18)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return r18, err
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

// WorkOf returns the id of the work an episode belongs to.
func (s *Service) WorkOf(ctx context.Context, episodeID int64) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT work_id FROM episodes WHERE id = ?`, episodeID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrEpisodeNotFound
	}
	return id, err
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
	root, err := s.libRoot(ctx)
	if err != nil {
		return "", err
	}
	abs := filepath.Join(root, filepath.FromSlash(path.String))
	if _, err := os.Stat(abs); err != nil {
		return "", library.ErrFileMissing
	}
	return abs, nil
}
