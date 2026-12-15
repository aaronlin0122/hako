package anime

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/aaronlin0122/hako/internal/audioprint"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/media"
)

// Where openings and endings are listened for, and what may be one.
const (
	// songWindow is how much of each end of an episode is fingerprinted.
	songWindow = 10 * 60.0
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
	// autoShared is how many other episodes must share an opening for it to
	// be skipped without asking: a recap, or music under one cold open,
	// is shared with one episode; the opening song with most of its
	// neighbours.
	autoShared = 2
	// autoShift is how much earlier or later than the work's usual opening
	// one may start and still be skipped without asking: cold opens differ,
	// but the opening song played over a finale's climax is not the opening.
	autoShift = 120.0
	// heardEdge is how near the end of the stretch heard an opening may
	// end before it counts as cut off there.
	heardEdge = 1.0
	// afterOpeningAsEnding is the most an episode may go on after the
	// opening song for that song to be its ending, as in a first episode:
	// a preview. A finale that plays the opening song over its climax goes
	// on to an ending of its own.
	afterOpeningAsEnding = 60.0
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
		tailStart = max(info.Duration-songWindow, info.Duration*0.55)
		head, err = s.tools().AudioPrint(ctx, f.video, stream, 0, min(songWindow, info.Duration*0.45))
		if err == nil {
			tail, err = s.tools().AudioPrint(ctx, f.video, stream, tailStart, info.Duration-tailStart)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Sound that cannot be read leaves the episode without songs, not
		// broken: it still plays, and is not read again until it changes.
		// A failure that may pass (ffmpeg being replaced, a slow drive
		// running out of time) is returned, to be tried again.
		if err != nil && !fileFault(err) {
			return err
		}
		if err != nil {
			slog.Warn("episode sound not fingerprinted", "episode", f.id, "err", err)
			head, tail = nil, nil
		}
	}
	// Not for an episode whose file was taken away while it was read: the
	// record would say the file it gets again was read.
	_, err = s.db.ExecContext(ctx, `INSERT INTO episode_songs (episode_id, file_size, file_mtime, head, tail, tail_start)
		SELECT id, ?, ?, ?, ?, ? FROM episodes WHERE id = ? AND path IS NOT NULL
		ON CONFLICT (episode_id) DO UPDATE SET file_size = excluded.file_size, file_mtime = excluded.file_mtime,
			head = excluded.head, tail = excluded.tail, tail_start = excluded.tail_start, pending = 1,
			opening_start = NULL, opening_end = NULL, opening_auto = 0, opening_shared = 0,
			ending_start = NULL, ending_end = NULL`,
		f.size, f.mtime, packPrint(head), packPrint(tail), tailStart, f.id)
	return err
}

func countTrue(of []bool) (n int) {
	for _, b := range of {
		if b {
			n++
		}
	}
	return n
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
// fingerprinted since its episodes were last compared, telling progress how
// many of the episodes waiting for it are done.
func (s *Service) matchPendingSongs(ctx context.Context, progress func(done, total int)) error {
	rows, err := s.db.QueryContext(ctx, `SELECT e.work_id, COUNT(*) FROM episode_songs s
		JOIN episodes e ON e.id = s.episode_id WHERE s.pending = 1 GROUP BY e.work_id`)
	if err != nil {
		return err
	}
	type work struct{ id, pending int64 }
	var works []work
	for rows.Next() {
		var w work
		if err := rows.Scan(&w.id, &w.pending); err != nil {
			rows.Close()
			return err
		}
		works = append(works, w)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var done, total int
	for _, w := range works {
		total += int(w.pending)
	}
	progress(0, total)
	for _, w := range works {
		if err := s.matchSongs(ctx, w.id); err != nil {
			return err
		}
		done += int(w.pending)
		progress(done, total)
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
	// openingShared is how many other episodes share the opening.
	openingShared int
	openingAuto   bool
}

// cutShort says whether an opening runs to the end of the stretch of the
// episode that was heard: after a long cold open the song goes on past it,
// so its end is not known, and skipping to it would land inside the song.
func cutShort(o *Span, ep printedEpisode) bool {
	return math.Abs(o.End-audioprint.Seconds(len(ep.head))) <= heardEdge
}

// nearAny reports whether of holds true for an episode compared with the
// i-th: songNeighbours or fewer places from it, or itself.
func nearAny(of []bool, i int) bool {
	for j := max(0, i-songNeighbours); j < len(of) && j <= i+songNeighbours; j++ {
		if of[j] {
			return true
		}
	}
	return false
}

// matchSongs finds the opening and ending of the work's episodes that
// were fingerprinted since they were last compared, and of the episodes
// near them, by comparing fingerprints with the episodes near each; the
// others keep what was found before.
func (s *Service) matchSongs(ctx context.Context, workID int64) error {
	rows, err := s.db.QueryContext(ctx, `SELECT s.episode_id, s.pending, s.opening_start, s.opening_end,
			s.opening_shared, s.opening_auto, s.ending_start, s.ending_end
		FROM episode_songs s JOIN episodes e ON e.id = s.episode_id
		WHERE e.work_id = ? AND e.path IS NOT NULL ORDER BY e.number`, workID)
	if err != nil {
		return err
	}
	var (
		eps     []printedEpisode
		found   []foundSongs
		pending []bool
	)
	for rows.Next() {
		var (
			e                                    printedEpisode
			p                                    bool
			f                                    foundSongs
			openStart, openEnd, endStart, endEnd sql.NullFloat64
		)
		if err := rows.Scan(&e.id, &p, &openStart, &openEnd, &f.openingShared, &f.openingAuto, &endStart, &endEnd); err != nil {
			rows.Close()
			return err
		}
		if openStart.Valid && openEnd.Valid {
			f.opening = &Span{Start: openStart.Float64, End: openEnd.Float64}
		}
		if endStart.Valid && endEnd.Valid {
			f.ending = &Span{Start: endStart.Float64, End: endEnd.Float64}
		}
		eps, found, pending = append(eps, e), append(found, f), append(pending, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	// An episode is found again when it or one it is compared with is new;
	// its fingerprints are read when it or one it is compared with is.
	redo := make([]bool, len(eps))
	for i := range eps {
		redo[i] = nearAny(pending, i)
	}
	for i := range eps {
		if nearAny(redo, i) {
			err := s.readPrint(ctx, &eps[i])
			if errors.Is(err, sql.ErrNoRows) {
				// Forgotten since it was listed: the others were marked to
				// be compared again, by the next analysis.
				return nil
			}
			if err != nil {
				return err
			}
		}
	}

	if err := findSongs(ctx, eps, found, redo); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// An episode forgotten meanwhile marked the others to be compared
	// again: what was found here is already out of date, and the marks
	// stay for the next analysis.
	var changed bool
	if err := tx.QueryRowContext(ctx, `SELECT count(*) <> ? OR coalesce(sum(s.pending), 0) <> ?
		FROM episode_songs s JOIN episodes e ON e.id = s.episode_id
		WHERE e.work_id = ? AND e.path IS NOT NULL`, len(eps), countTrue(pending), workID).Scan(&changed); err != nil {
		return err
	}
	if changed {
		return nil
	}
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
			opening_auto = ?, opening_shared = ?, ending_start = ?, ending_end = ? WHERE episode_id = ?`,
			openStart, openEnd, f.openingAuto, f.openingShared, endStart, endEnd, e.id); err != nil {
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

// readPrint reads an episode's fingerprints and the times of its chapter marks.
func (s *Service) readPrint(ctx context.Context, e *printedEpisode) error {
	var (
		head, tail []byte
		raw        string
	)
	if err := s.db.QueryRowContext(ctx, `SELECT s.head, s.tail, s.tail_start, COALESCE(m.info, '')
		FROM episode_songs s LEFT JOIN episode_media m ON m.episode_id = s.episode_id
		WHERE s.episode_id = ?`, e.id).Scan(&head, &tail, &e.tailStart, &raw); err != nil {
		return err
	}
	e.head, e.tail = unpackPrint(head), unpackPrint(tail)
	var info media.Info
	if json.Unmarshal([]byte(raw), &info) == nil {
		for _, c := range info.Chapters {
			e.cuts = append(e.cuts, c.Start-info.StartTime, c.End-info.StartTime)
		}
	}
	return nil
}

// findSongs finds again the songs of the episodes redo marks, in found:
// its opening, the stretch of its start that the most episodes near it
// share with it, the longest of those, and its ending, the longest stretch
// of its end it shares with one. An episode whose end shares nothing with
// another's end may end with the opening song instead, as first episodes
// often do. The fingerprints of an episode not marked are read only where
// one near it is. Whether each opening is skipped without asking is
// decided again for all: one shared with too few others, or unlike the
// work's usual opening, is only offered.
// eachAtOnce calls do for 0 to n-1 on half the processors, leaving the
// rest for whoever is watching, until ctx ends.
func eachAtOnce(ctx context.Context, n int, do func(k int)) error {
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(n, max(1, runtime.NumCPU()/2)) {
		wg.Go(func() {
			for ctx.Err() == nil {
				k := int(next.Add(1) - 1)
				if k >= n {
					return
				}
				do(k)
			}
		})
	}
	wg.Wait()
	return ctx.Err()
}

func findSongs(ctx context.Context, eps []printedEpisode, found []foundSongs, redo []bool) error {
	for i := range found {
		if redo[i] {
			found[i] = foundSongs{}
		}
	}
	shortest, longest := audioprint.Frames(shortestSong), audioprint.Frames(longestSong)
	longer := func(cur **Span, start, end float64) {
		if *cur == nil || end-start > (*cur).End-(*cur).Start {
			*cur = &Span{Start: start, End: end}
		}
	}
	match := func(a, b []uint32) (audioprint.Match, bool) {
		if len(a) == 0 || len(b) == 0 {
			return audioprint.Match{}, false
		}
		m, ok := audioprint.Longest(a, b, shortest)
		return m, ok && m.Len <= longest
	}
	// What each episode's start and end share with each episode near it,
	// compared on several processors at once: a season is some sixty
	// comparisons of ten minutes each.
	type pairing struct {
		i, j int
		tail bool
	}
	var pairings []pairing
	for i := range eps {
		for j := i + 1; j < len(eps) && j <= i+songNeighbours; j++ {
			if redo[i] || redo[j] {
				pairings = append(pairings, pairing{i, j, false}, pairing{i, j, true})
			}
		}
	}
	matches := make([]audioprint.Match, len(pairings))
	matched := make([]bool, len(pairings))
	if err := eachAtOnce(ctx, len(pairings), func(k int) {
		p := pairings[k]
		if p.tail {
			matches[k], matched[k] = match(eps[p.i].tail, eps[p.j].tail)
		} else {
			matches[k], matched[k] = match(eps[p.i].head, eps[p.j].head)
		}
	}); err != nil {
		return err
	}
	heads := make([][]Span, len(eps))
	for k, p := range pairings {
		if !matched[k] {
			continue
		}
		// Kept for each episode found again, where its print begins.
		keep := func(i int, start, end float64) { heads[i] = append(heads[i], Span{Start: start, End: end}) }
		aStart, bStart := 0.0, 0.0
		if p.tail {
			keep = func(i int, start, end float64) { longer(&found[i].ending, start, end) }
			aStart, bStart = eps[p.i].tailStart, eps[p.j].tailStart
		}
		if redo[p.i] {
			s, e := matches[k].SpanA()
			keep(p.i, aStart+s, aStart+e)
		}
		if redo[p.j] {
			s, e := matches[k].SpanB()
			keep(p.j, bStart+s, bStart+e)
		}
	}
	for i, spans := range heads {
		if redo[i] {
			found[i].opening, found[i].openingShared = mostShared(spans)
		}
	}
	for i := range eps {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !redo[i] || found[i].ending != nil {
			continue
		}
		for j := max(0, i-songNeighbours); j < len(eps) && j <= i+songNeighbours; j++ {
			// Only the opening of the other: a next episode's recap of how
			// this one ended is not a song.
			o := found[j].opening
			if j == i || o == nil {
				continue
			}
			m, ok := match(eps[i].tail, eps[j].head)
			if !ok {
				continue
			}
			bs, be := m.SpanB()
			if min(be, o.End)-max(bs, o.Start) < (be-bs)/2 {
				continue
			}
			s, e := m.SpanA()
			if audioprint.Seconds(len(eps[i].tail))-e > afterOpeningAsEnding {
				continue
			}
			longer(&found[i].ending, eps[i].tailStart+s, eps[i].tailStart+e)
		}
	}

	for i := range found {
		if redo[i] && found[i].opening != nil {
			snap(found[i].opening, eps[i].cuts)
		}
		if redo[i] && found[i].ending != nil {
			snap(found[i].ending, eps[i].cuts)
		}
	}
	// The usual opening is of those near the episode shared widely enough:
	// music under one cold open says nothing of the opening song, and a
	// work whose opening changes halfway has two usual ones. An episode
	// none near was found again keeps what it had: its fingerprints were
	// not read, so whether its opening is cut short is not known here.
	for i := range found {
		f := &found[i]
		if !nearAny(redo, i) {
			continue
		}
		if f.opening == nil || f.openingShared < autoShared || cutShort(f.opening, eps[i]) {
			f.openingAuto = false
			continue
		}
		var lengths, starts []float64
		for j := max(0, i-songNeighbours); j < len(found) && j <= i+songNeighbours; j++ {
			if o := found[j].opening; o != nil && found[j].openingShared >= autoShared {
				lengths = append(lengths, o.End-o.Start)
				starts = append(starts, o.Start)
			}
		}
		usual, usualStart := median(lengths), median(starts)
		f.openingAuto = math.Abs(f.opening.End-f.opening.Start-usual) <= usual*autoSpread &&
			math.Abs(f.opening.Start-usualStart) <= autoShift
	}
	return nil
}

// mostShared picks, of what an episode shares with each episode near it,
// the stretch the most of them share, and how many share it; nil where it
// shares nothing. Two stretches are the same when they overlap by at least
// half the shorter. Of those the same, it keeps what most agree on: one
// that also shares the scene after the song (its recap begins with this
// episode's first scene) must not carry the opening into the story.
func mostShared(spans []Span) (*Span, int) {
	same := func(a, b Span) bool {
		return min(a.End, b.End)-max(a.Start, b.Start) >= min(a.End-a.Start, b.End-b.Start)/2
	}
	best, shared := -1, 0
	for i, a := range spans {
		n := 0
		for _, b := range spans {
			if same(a, b) {
				n++
			}
		}
		if n > shared || n == shared && a.End-a.Start > spans[best].End-spans[best].Start {
			best, shared = i, n
		}
	}
	if best < 0 {
		return nil, 0
	}
	var starts, ends []float64
	for _, b := range spans {
		if same(spans[best], b) {
			starts, ends = append(starts, b.Start), append(ends, b.End)
		}
	}
	slices.Sort(starts)
	slices.Sort(ends)
	// Of two in the middle, the later start and the earlier end.
	agreed := Span{Start: starts[len(starts)/2], End: ends[(len(ends)-1)/2]}
	if agreed.End <= agreed.Start {
		agreed = spans[best]
	}
	return &agreed, shared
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
	SongFromChapter SongSource = "chapter"    // a chapter mark named for it
	SongFromEar     SongSource = "ear"        // found by comparing episodes
	SongNone        SongSource = "none"       // neither knows one
	SongWaiting     SongSource = "waiting"    // an analysis under way or queued will analyse or compare it
	SongLater       SongSource = "later"      // still to be analysed, by the next analysis
	SongUnreadable  SongSource = "unreadable" // the file could not be analysed, and will not be until it changes
	SongMissing     SongSource = "missing"    // the file is not where it was
	SongNoFFmpeg    SongSource = "no_ffmpeg"  // still to be analysed, which needs ffmpeg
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
	root, err := s.animeRoot(ctx)
	if err != nil {
		return nil, err
	}
	var analyzing bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM jobs WHERE kind = ? AND status IN (?, ?)
		AND coalesce(json_extract(payload, '$.workId'), 0) IN (0, ?))`, analyzeJobKind, jobs.Queued, jobs.Running, workID).
		Scan(&analyzing); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT e.id, e.number, e.path, COALESCE(m.info, ''),
			s.episode_id IS NOT NULL AND s.file_size = m.file_size AND s.file_mtime = m.file_mtime,
			s.pending = 0, COALESCE(length(s.head), 0) = 0,
			s.opening_start, s.opening_end, COALESCE(s.opening_auto, 0), s.ending_start, s.ending_end,
			EXISTS (SELECT 1 FROM analysis_failures f WHERE f.episode_id = e.id)
		FROM episodes e
		LEFT JOIN episode_media m ON m.episode_id = e.id
		LEFT JOIN episode_songs s ON s.episode_id = e.id
		WHERE e.work_id = ? AND e.path IS NOT NULL ORDER BY e.number`, workID)
	if err != nil {
		return nil, err
	}
	type row struct {
		EpisodeSongs
		path, raw                            string
		printed, compared                    sql.NullBool
		openStart, openEnd, endStart, endEnd sql.NullFloat64
		auto, failed, unheard                bool
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.EpisodeID, &r.Number, &r.path, &r.raw, &r.printed, &r.compared, &r.unheard, &r.openStart, &r.openEnd,
			&r.auto, &r.endStart, &r.endEnd, &r.failed); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]EpisodeSongs, 0, len(list))
	for _, r := range list {
		e := r.EpisodeSongs
		video := filepath.Join(root, filepath.FromSlash(r.path))
		_, statErr := os.Stat(video)
		var info media.Info
		if r.raw != "" && json.Unmarshal([]byte(r.raw), &info) == nil {
			// As the player reads them, chapters of a file analysed before
			// chapters were read included.
			if statErr == nil {
				filled, err := s.filledIn(ctx, &episodeFile{id: e.EpisodeID, video: video}, &info)
				if err != nil {
					return nil, err
				}
				info = *filled
			}
			e.Opening, e.Ending = songOf(&info, openingTitle), songOf(&info, endingTitle)
		}
		// A file whose sound was read is not unreadable for a thumbnail
		// that failed. Sound printSongs could not read is stored empty, as
		// for a file with none to read.
		unreadable := r.failed && !r.printed.Bool ||
			r.printed.Bool && r.unheard && defaultAudio(&info) >= 0 && info.Duration >= shortestEpisode
		pick := func(chapter *Span, start, end sql.NullFloat64, auto bool) (*Span, SongSource) {
			switch {
			case chapter != nil:
				return chapter, SongFromChapter
			case statErr != nil:
				return nil, SongMissing
			case unreadable:
				return nil, SongUnreadable
			case r.raw == "" || !r.printed.Bool || !r.compared.Bool:
				switch {
				case s.tools() == nil:
					return nil, SongNoFFmpeg
				case analyzing:
					return nil, SongWaiting
				}
				return nil, SongLater
			case start.Valid && end.Valid:
				return &Span{Start: start.Float64, End: end.Float64, Auto: auto}, SongFromEar
			}
			return nil, SongNone
		}
		e.Opening, e.OpeningFrom = pick(e.Opening, r.openStart, r.openEnd, r.auto)
		e.Ending, e.EndingFrom = pick(e.Ending, r.endStart, r.endEnd, true)
		out = append(out, e)
	}
	return out, nil
}
