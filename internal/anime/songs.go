package anime

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"slices"

	"github.com/aaronlin0122/hako/internal/audioprint"
	"github.com/aaronlin0122/hako/internal/media"
)

// Where openings and endings are listened for, and what may be one.
const (
	// songWindow is how much of each end of an episode is fingerprinted.
	songWindow = 6 * 60.0
	// shortestEpisode is the shortest episode listened to: a short's ends
	// are most of it.
	shortestEpisode = 5 * 60.0
	shortestSong    = 15.0
	// longestSong: more than this shared is not a song but the same scene,
	// or the same file twice.
	longestSong = 180.0
	// songNeighbours is how many episodes on each side an episode is
	// compared with: near enough to share the song when it changes in the
	// middle of a run, few enough that a long series stays quick.
	songNeighbours = 3
	// chapterSnap is how close an end of a song found by ear must be to a
	// chapter mark to be moved onto it: marks are cut where the song is.
	chapterSnap = 2.0
	// autoSpread is how much shorter or longer than the work's usual
	// opening one may be and still be skipped without asking.
	autoSpread = 0.2
)

// printSongs fingerprints the start and end of an episode's sound, unless
// that was done for this very file, and marks its work to be compared again.
func (s *Service) printSongs(ctx context.Context, f *episodeFile, info *media.Info) error {
	var size, mtime int64
	err := s.db.QueryRowContext(ctx, `SELECT file_size, file_mtime FROM episode_songs WHERE episode_id = ?`, f.id).
		Scan(&size, &mtime)
	if err == nil && size == f.size && mtime == f.mtime {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var (
		head, tail []uint32
		tailStart  float64
	)
	if stream := defaultAudio(info); stream >= 0 && info.Duration >= shortestEpisode {
		if head, err = s.tools().AudioPrint(ctx, f.video, stream, 0, min(songWindow, info.Duration*0.45)); err != nil {
			return err
		}
		tailStart = max(info.Duration-songWindow, info.Duration*0.55)
		if tail, err = s.tools().AudioPrint(ctx, f.video, stream, tailStart, info.Duration-tailStart); err != nil {
			return err
		}
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO episode_songs (episode_id, file_size, file_mtime, head, tail, tail_start)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (episode_id) DO UPDATE SET file_size = excluded.file_size, file_mtime = excluded.file_mtime,
			head = excluded.head, tail = excluded.tail, tail_start = excluded.tail_start, pending = 1,
			opening_start = NULL, opening_end = NULL, opening_auto = 0, ending_start = NULL, ending_end = NULL`,
		f.id, f.size, f.mtime, packPrint(head), packPrint(tail), tailStart)
	return err
}

func packPrint(h []uint32) []byte {
	b := make([]byte, 4*len(h))
	for i, v := range h {
		binary.LittleEndian.PutUint32(b[4*i:], v)
	}
	return b
}

func unpackPrint(b []byte) []uint32 {
	h := make([]uint32, len(b)/4)
	for i := range h {
		h[i] = binary.LittleEndian.Uint32(b[4*i:])
	}
	return h
}

// matchPendingSongs compares the episodes of every work with an episode
// fingerprinted since its episodes were last compared.
func (s *Service) matchPendingSongs(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT e.work_id FROM episode_songs s
		JOIN episodes e ON e.id = s.episode_id WHERE s.pending = 1`)
	if err != nil {
		return err
	}
	var works []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		works = append(works, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range works {
		if err := s.matchSongs(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// printedEpisode is what an episode's songs are found from.
type printedEpisode struct {
	id         int64
	head, tail []uint32
	tailStart  float64
	// cuts are the times of the file's chapter marks.
	cuts []float64
}

// foundSongs are an episode's opening and ending, found by ear.
type foundSongs struct {
	opening, ending *Span
	openingAuto     bool
}

// matchSongs finds the opening and ending of each of a work's episodes
// by comparing its fingerprints with those of the episodes near it.
func (s *Service) matchSongs(ctx context.Context, workID int64) error {
	rows, err := s.db.QueryContext(ctx, `SELECT s.episode_id, s.head, s.tail, s.tail_start, COALESCE(m.info, '')
		FROM episode_songs s JOIN episodes e ON e.id = s.episode_id
		LEFT JOIN episode_media m ON m.episode_id = s.episode_id
		WHERE e.work_id = ? AND e.path IS NOT NULL ORDER BY e.number`, workID)
	if err != nil {
		return err
	}
	var eps []printedEpisode
	for rows.Next() {
		var (
			e          printedEpisode
			head, tail []byte
			raw        string
		)
		if err := rows.Scan(&e.id, &head, &tail, &e.tailStart, &raw); err != nil {
			rows.Close()
			return err
		}
		e.head, e.tail = unpackPrint(head), unpackPrint(tail)
		var info media.Info
		if json.Unmarshal([]byte(raw), &info) == nil {
			for _, c := range info.Chapters {
				e.cuts = append(e.cuts, c.Start-info.StartTime, c.End-info.StartTime)
			}
		}
		eps = append(eps, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	found := findSongs(eps)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i, e := range eps {
		f := found[i]
		var openStart, openEnd, endStart, endEnd sql.NullFloat64
		if f.opening != nil {
			openStart = sql.NullFloat64{Float64: f.opening.Start, Valid: true}
			openEnd = sql.NullFloat64{Float64: f.opening.End, Valid: true}
		}
		if f.ending != nil {
			endStart = sql.NullFloat64{Float64: f.ending.Start, Valid: true}
			endEnd = sql.NullFloat64{Float64: f.ending.End, Valid: true}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE episode_songs SET pending = 0, opening_start = ?, opening_end = ?,
			opening_auto = ?, ending_start = ?, ending_end = ? WHERE episode_id = ?`,
			openStart, openEnd, f.openingAuto, endStart, endEnd, e.id); err != nil {
			return err
		}
	}
	// An episode without a file has no row compared above; nothing stays pending.
	if _, err := tx.ExecContext(ctx, `UPDATE episode_songs SET pending = 0
		WHERE episode_id IN (SELECT id FROM episodes WHERE work_id = ?)`, workID); err != nil {
		return err
	}
	return tx.Commit()
}

// findSongs finds each episode's opening, the longest stretch of its start
// it shares with an episode near it, and its ending, the same at its end.
// An episode whose end shares nothing with another's end may end with the
// opening song instead, as first episodes often do.
func findSongs(eps []printedEpisode) []foundSongs {
	found := make([]foundSongs, len(eps))
	shortest, longest := audioprint.Frames(shortestSong), audioprint.Frames(longestSong)
	longer := func(cur **Span, start, end float64) {
		if *cur == nil || end-start > (*cur).End-(*cur).Start {
			*cur = &Span{Start: start, End: end}
		}
	}
	// compare finds what a and b share and keeps it for episodes i and j,
	// whose prints begin at aStart and bStart.
	compare := func(a, b []uint32, aStart, bStart float64, i, j int, song func(*foundSongs) **Span) {
		if len(a) == 0 || len(b) == 0 {
			return
		}
		m, ok := audioprint.Longest(a, b, shortest)
		if !ok || m.Len > longest {
			return
		}
		s, e := m.SpanA()
		longer(song(&found[i]), aStart+s, aStart+e)
		if j >= 0 {
			s, e = m.SpanB()
			longer(song(&found[j]), bStart+s, bStart+e)
		}
	}
	opening := func(f *foundSongs) **Span { return &f.opening }
	ending := func(f *foundSongs) **Span { return &f.ending }
	for i := range eps {
		for j := i + 1; j < len(eps) && j <= i+songNeighbours; j++ {
			compare(eps[i].head, eps[j].head, 0, 0, i, j, opening)
			compare(eps[i].tail, eps[j].tail, eps[i].tailStart, eps[j].tailStart, i, j, ending)
		}
	}
	for i := range eps {
		if found[i].ending != nil {
			continue
		}
		for j := max(0, i-songNeighbours); j < len(eps) && j <= i+songNeighbours; j++ {
			if j != i {
				compare(eps[i].tail, eps[j].head, eps[i].tailStart, 0, i, -1, ending)
			}
		}
	}

	var lengths []float64
	for i := range found {
		if o := found[i].opening; o != nil {
			lengths = append(lengths, o.End-o.Start)
		}
	}
	usual := median(lengths)
	for i := range found {
		f := &found[i]
		if f.opening != nil {
			f.openingAuto = math.Abs(f.opening.End-f.opening.Start-usual) <= usual*autoSpread
			snap(f.opening, eps[i].cuts)
		}
		if f.ending != nil {
			snap(f.ending, eps[i].cuts)
		}
	}
	return found
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	xs = slices.Clone(xs)
	slices.Sort(xs)
	return xs[len(xs)/2]
}

// snap moves each end of span onto the nearest chapter mark within
// chapterSnap seconds.
func snap(span *Span, cuts []float64) {
	near := func(t float64) float64 {
		best, dist := t, chapterSnap
		for _, c := range cuts {
			if d := math.Abs(c - t); d <= dist {
				best, dist = c, d
			}
		}
		return best
	}
	span.Start, span.End = near(span.Start), near(span.End)
}

// foundSongs are the opening and ending found by ear in the episode's
// file as it is now; nil where none was.
func (s *Service) foundSongs(ctx context.Context, f *episodeFile) (opening, ending *Span, err error) {
	var (
		openStart, openEnd, endStart, endEnd sql.NullFloat64
		auto                                 bool
	)
	err = s.db.QueryRowContext(ctx, `SELECT opening_start, opening_end, opening_auto, ending_start, ending_end
		FROM episode_songs WHERE episode_id = ? AND file_size = ? AND file_mtime = ?`, f.id, f.size, f.mtime).
		Scan(&openStart, &openEnd, &auto, &endStart, &endEnd)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if openStart.Valid && openEnd.Valid {
		opening = &Span{Start: openStart.Float64, End: openEnd.Float64, Auto: auto}
	}
	if endStart.Valid && endEnd.Valid {
		ending = &Span{Start: endStart.Float64, End: endEnd.Float64, Auto: true}
	}
	return opening, ending, nil
}

// SongSource says where an episode's opening or ending comes from.
type SongSource string

const (
	SongFromChapter SongSource = "chapter" // a chapter mark named for it
	SongFromEar     SongSource = "ear"     // found by comparing episodes
	SongNone        SongSource = "none"    // neither knows one
	SongWaiting     SongSource = "waiting" // the episode is still to be analysed or compared
)

// EpisodeSongs are an episode's opening and ending, and where each comes from.
type EpisodeSongs struct {
	EpisodeID               int64
	Number                  float64
	Opening, Ending         *Span
	OpeningFrom, EndingFrom SongSource
}

// WorkSongs lists the opening and ending of each of a work's episodes
// that has a file, for the admin to see what the player will offer.
func (s *Service) WorkSongs(ctx context.Context, workID int64) ([]EpisodeSongs, error) {
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM works WHERE id = ?)`, workID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrWorkNotFound
	}
	rows, err := s.db.QueryContext(ctx, `SELECT e.id, e.number, COALESCE(m.info, ''),
			s.episode_id IS NOT NULL AND s.file_size = m.file_size AND s.file_mtime = m.file_mtime AND s.pending = 0,
			s.opening_start, s.opening_end, COALESCE(s.opening_auto, 0), s.ending_start, s.ending_end
		FROM episodes e
		LEFT JOIN episode_media m ON m.episode_id = e.id
		LEFT JOIN episode_songs s ON s.episode_id = e.id
		WHERE e.work_id = ? AND e.path IS NOT NULL ORDER BY e.number`, workID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EpisodeSongs
	for rows.Next() {
		var (
			e                                    EpisodeSongs
			raw                                  string
			compared                             sql.NullBool
			openStart, openEnd, endStart, endEnd sql.NullFloat64
			auto                                 bool
		)
		if err := rows.Scan(&e.EpisodeID, &e.Number, &raw, &compared, &openStart, &openEnd, &auto,
			&endStart, &endEnd); err != nil {
			return nil, err
		}
		var info media.Info
		if raw != "" && json.Unmarshal([]byte(raw), &info) == nil {
			e.Opening, e.Ending = songOf(&info, openingTitle), songOf(&info, endingTitle)
		}
		pick := func(chapter *Span, start, end sql.NullFloat64, auto bool) (*Span, SongSource) {
			switch {
			case chapter != nil:
				return chapter, SongFromChapter
			case raw == "" || !compared.Bool:
				return nil, SongWaiting
			case start.Valid && end.Valid:
				return &Span{Start: start.Float64, End: end.Float64, Auto: auto}, SongFromEar
			}
			return nil, SongNone
		}
		e.Opening, e.OpeningFrom = pick(e.Opening, openStart, openEnd, auto)
		e.Ending, e.EndingFrom = pick(e.Ending, endStart, endEnd, true)
		out = append(out, e)
	}
	return out, rows.Err()
}
