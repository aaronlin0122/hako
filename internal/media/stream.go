package media

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/child"
	"github.com/aaronlin0122/hako/internal/disk"
)

var (
	// ErrSegmentRange means a segment index past the end of the stream.
	ErrSegmentRange = apperr.New(apperr.NotFound, "segment_out_of_range")
	// ErrStreamNoSpace is a run not started for want of room for its
	// segments: filling the disk would stop the database too.
	ErrStreamNoSpace = apperr.New(apperr.Unavailable, "stream_no_space")
)

// Streamer turns files into HLS segments on demand. Each (file, rendition,
// audio track) gets a session, whose ffmpeg runs write segments into its
// folder. A request for a segment a run will reach soon waits for it; any
// other request starts a run there, so viewers at different places in the
// same stream each get their own run and never stop each other's.
type Streamer struct {
	tools *Tools
	dir   string
	// MaxRunning is how many ffmpeg runs may encode at once before an idle
	// one is stopped to make room. Runs someone is watching are never
	// stopped; up to twice as many run before a new one waits.
	MaxRunning int
	// IdleAfter is how long an unused session, or an unrequested segment,
	// is kept.
	IdleAfter time.Duration

	mu       sync.Mutex
	sessions map[string]*session
	opened   int // sessions ever opened; numbers their folders
}

// StreamSource names what to stream.
type StreamSource struct {
	// Key identifies the file's current content, e.g. its episode and
	// modification time, so a replaced file never reuses old segments.
	Key     string
	Path    string
	Info    *Info
	Variant Variant
	// Audio is the audio stream index, or -1 for none.
	Audio int
	// Viewer is who asks, a user or an address: each may have
	// perViewer runs encoding at once, for any streams.
	Viewer string
}

const (
	// lookAhead is how many segments past a run's newest a request may be
	// and still wait for that run instead of starting another.
	lookAhead = 4
	// runAhead is how far past the furthest segment asked of it a run
	// encodes before it stops; the next request past it starts a new run.
	runAhead = 30
	// busyFor is how long after its last request a run counts as watched;
	// aheadQuiet is that time for a run already lookAhead segments past
	// its last request, which a player seldom leaves for longer.
	busyFor    = 15 * time.Second
	aheadQuiet = 2 * time.Second
	// failedFor is how long a failed run's error is given to requests for
	// the segment it failed on, before another run is tried.
	failedFor = 20 * time.Second
	// recheck is how often a waiting request looks again, e.g. for room.
	recheck = time.Second
	// minFree is the room on the segments' disk below which no run starts.
	minFree = 1 << 30
	// perViewer is how many runs one viewer may have encoding: one to
	// watch, one left by a seek. A third stops their oldest one nobody
	// waits on, so one viewer cannot take every run there is.
	perViewer = 2
	// stallAfter is how long a run may go without finishing a segment
	// before it counts as hung and is stopped: a segment takes seconds.
	stallAfter = 90 * time.Second
)

// errStalled is a run stopped for finishing no segment in stallAfter.
var errStalled = errors.New("ffmpeg made no segment in time")

type session struct {
	src     StreamSource
	dir     string
	bounds  []float64
	lastUse time.Time

	done    map[int]*segment
	started int // runs ever started; numbers their folders
	runs    []*run
	changed chan struct{} // closed and replaced whenever done or runs change
}

type segment struct {
	path string
	used time.Time // when it was written or last requested
}

type run struct {
	viewer string
	first  int
	newest int // newest finished segment, first-1 before any
	want   int // furthest segment asked of this run
	wanted time.Time
	// progressed is when the run started or last finished a segment.
	progressed time.Time
	waiters    int // requests waiting on this run now
	cancel     context.CancelFunc
	exited     bool
	ended      time.Time
	err        error
	stopped    bool // stopped on purpose; its exit is not an error
}

// NewStreamer keeps its segments under dir. What an earlier hako left there
// is deleted; a file still held open (an ffmpeg that outlived it) is left
// for the next start, and this one writes into a folder of its own.
func NewStreamer(tools *Tools, dir string) (*Streamer, error) {
	if err := os.RemoveAll(dir); err != nil {
		slog.Warn("old stream segments not all deleted", "err", err)
	}
	dir = filepath.Join(dir, strconv.FormatInt(time.Now().UnixNano(), 36))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Streamer{tools: tools, dir: dir, MaxRunning: 3, IdleAfter: 3 * time.Minute, sessions: map[string]*session{}}, nil
}

// Run removes idle sessions and old segments until ctx ends, then stops
// every ffmpeg.
func (s *Streamer) Run(ctx context.Context) {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			s.mu.Lock()
			for key, ss := range s.sessions {
				s.drop(key, ss)
			}
			s.mu.Unlock()
			return
		case <-tick.C:
			s.tidy(time.Now())
		}
	}
}

// tidy drops idle sessions and deletes segments nobody asked for lately.
func (s *Streamer) tidy(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, ss := range s.sessions {
		if now.Sub(ss.lastUse) > s.IdleAfter {
			s.drop(key, ss)
			continue
		}
		ss.unstick(now)
		for n, seg := range ss.done {
			if now.Sub(seg.used) <= s.IdleAfter {
				continue
			}
			// A file being sent cannot be deleted on Windows; try again later.
			if err := os.Remove(seg.path); err == nil || errors.Is(err, fs.ErrNotExist) {
				delete(ss.done, n)
			}
		}
		ss.forget(now)
	}
}

// drop stops a session and deletes its segments. s.mu is held.
func (s *Streamer) drop(key string, ss *session) {
	for _, r := range ss.runs {
		r.stop()
	}
	delete(s.sessions, key)
	go func() {
		// Give the killed ffmpeg a moment to release its files (Windows).
		time.Sleep(2 * time.Second)
		os.RemoveAll(ss.dir)
	}()
}

// Segment returns the path of segment index of src once it is complete.
func (s *Streamer) Segment(ctx context.Context, src StreamSource, index int) (string, error) {
	key := fmt.Sprintf("%s-%s-a%d", src.Key, src.Variant.Name, src.Audio)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	for {
		path, wait, r, err := s.next(key, src, index)
		if err != nil || path != "" {
			return path, err
		}
		select {
		case <-wait:
		case <-time.After(recheck):
		case <-ctx.Done():
		}
		if r != nil {
			s.mu.Lock()
			r.waiters--
			s.mu.Unlock()
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
	}
}

// next returns the segment's path if it is ready. Otherwise it returns what
// to wait on, starting a run if none will reach the segment soon; r is the
// run waited on, whose waiters the caller takes back after waiting.
func (s *Streamer) next(key string, src StreamSource, index int) (path string, wait <-chan struct{}, r *run, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	ss := s.sessions[key]
	if ss == nil {
		// A folder per session, never reused: a dropped session's folder
		// is deleted a little later, possibly after the same key is back.
		s.opened++
		ss = &session{src: src, dir: filepath.Join(s.dir, fmt.Sprintf("%s-%d", safeKey(key), s.opened)),
			bounds: Boundaries(src.Info, src.Variant),
			done:   map[int]*segment{}, changed: make(chan struct{})}
		s.sessions[key] = ss
	}
	ss.lastUse = now
	if index < 0 || index >= len(ss.bounds) {
		return "", nil, nil, ErrSegmentRange
	}
	if seg, ok := ss.done[index]; ok {
		seg.used = now
		// Keep the run this viewer is following going.
		for _, r := range ss.runs {
			if !r.exited && r.first <= index && index <= r.newest {
				r.ask(index, now)
			}
		}
		return seg.path, nil, nil, nil
	}
	ss.unstick(now)
	ss.forget(now)
	for _, c := range ss.runs {
		switch {
		case c.exited:
			if c.err != nil && c.first <= index && index <= c.newest+1 {
				// ffmpeg failed on the way to this segment; trying again at
				// once would fail the same way.
				return "", nil, nil, c.err
			}
		case c.first <= index && c.newest < index && index <= c.newest+lookAhead:
			if r == nil || c.newest > r.newest {
				r = c
			}
		}
	}
	if r == nil {
		if !s.makeRoomFor(src.Viewer) || !s.makeRoomForGuests(src.Viewer, now) || !s.makeRoom(now) {
			return "", ss.changed, nil, nil
		}
		if r, err = s.start(ss, index); err != nil {
			return "", nil, nil, err
		}
	}
	r.ask(index, now)
	r.waiters++
	return "", ss.changed, r, nil
}

// start starts an ffmpeg run for ss at segment first. s.mu is held.
func (s *Streamer) start(ss *session, first int) (*run, error) {
	if free, err := disk.Free(s.dir); err == nil && free < minFree {
		slog.Warn("stream not started: disk nearly full", "dir", s.dir, "free", free)
		return nil, ErrStreamNoSpace
	}
	// Each run writes into its own folder, so a run never rewrites a
	// segment that is already being served.
	ss.started++
	dir := filepath.Join(ss.dir, strconv.Itoa(ss.started))
	args := s.tools.segmentArgs(ss.src.Path, ss.src.Info, ss.src.Variant, ss.src.Audio, first, dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &run{viewer: ss.src.Viewer, first: first, newest: first - 1, want: first, progressed: time.Now(), cancel: cancel}
	cmd := exec.CommandContext(ctx, s.tools.FFmpeg, args...)
	hideWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	var stderr strings.Builder
	cmd.Stderr = &limitedWriter{w: &stderr, n: 4096}
	if err := child.Start(cmd, 0); err != nil {
		cancel()
		return nil, err
	}
	ss.runs = append(ss.runs, r)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			// Each line is "<n>.ts,<start>,<end>" for a finished segment.
			name, _, _ := strings.Cut(sc.Text(), ",")
			n, err := strconv.Atoi(strings.TrimSuffix(filepath.Base(name), ".ts"))
			if err != nil {
				continue
			}
			path := filepath.Join(dir, strconv.Itoa(n)+".ts")
			s.mu.Lock()
			now := time.Now()
			r.newest, r.progressed = max(r.newest, n), now
			if old, ok := ss.done[n]; ok {
				// Another run made this segment already, and it may be
				// being sent: keep that one. A run nobody waits on that
				// has caught up with another only makes copies; stop it.
				os.Remove(path)
				old.used = now
				if r.waiters == 0 {
					r.stop()
				}
			} else {
				ss.done[n] = &segment{path: path, used: now}
			}
			if r.waiters == 0 && r.newest >= r.want+runAhead {
				r.stop()
			}
			ss.notify()
			s.mu.Unlock()
		}
		err := cmd.Wait()
		cancel()
		s.mu.Lock()
		r.exited, r.ended = true, time.Now()
		if err != nil && !r.stopped {
			r.err = fmt.Errorf("ffmpeg: %w: %s", err, lastLines(stderr.String(), 3))
			slog.Warn("stream failed", "file", filepath.Base(ss.src.Path), "variant", ss.src.Variant.Name, "err", r.err)
		}
		ss.forget(r.ended)
		ss.notify()
		s.mu.Unlock()
	}()
	return r, nil
}

// makeRoomFor reports whether viewer may start another run, stopping
// their least recently watched run nobody waits on when they have
// perViewer encoding. s.mu is held.
func (s *Streamer) makeRoomFor(viewer string) bool {
	var (
		running int
		oldest  *run
	)
	for _, ss := range s.sessions {
		for _, r := range ss.runs {
			if r.exited || r.stopped || r.viewer != viewer {
				continue
			}
			running++
			if r.waiters == 0 && (oldest == nil || r.wanted.Before(oldest.wanted)) {
				oldest = r
			}
		}
	}
	if running < perViewer {
		return true
	}
	if oldest != nil {
		oldest.stop()
		return true
	}
	return false
}

// GuestPrefix starts the viewer of one watching through a link, without an
// account: such viewers are told apart only by their address.
const GuestPrefix = "ip:"

// makeRoomForGuests reports whether viewer may start another run: guests
// together keep at most MaxRunning-1 encoding, stopping their least
// recently watched idle one, so a few addresses with a link cannot take
// every run from those signed in. A run a guest still watches is kept: a
// new guest waits for one to go idle rather than take it. s.mu is held.
func (s *Streamer) makeRoomForGuests(viewer string, now time.Time) bool {
	if !strings.HasPrefix(viewer, GuestPrefix) {
		return true
	}
	var (
		running int
		oldest  *run
	)
	for _, ss := range s.sessions {
		for _, r := range ss.runs {
			if r.exited || r.stopped || !strings.HasPrefix(r.viewer, GuestPrefix) {
				continue
			}
			running++
			if r.idle(now) && (oldest == nil || r.wanted.Before(oldest.wanted)) {
				oldest = r
			}
		}
	}
	if running < max(1, s.MaxRunning-1) {
		return true
	}
	if oldest != nil {
		oldest.stop()
		return true
	}
	return false
}

// makeRoom reports whether another run may start, stopping the least
// recently watched idle run when MaxRunning are encoding. s.mu is held.
func (s *Streamer) makeRoom(now time.Time) bool {
	var (
		running int
		idle    *run
	)
	for _, ss := range s.sessions {
		for _, r := range ss.runs {
			if r.exited || r.stopped {
				continue
			}
			running++
			if r.idle(now) && (idle == nil || r.wanted.Before(idle.wanted)) {
				idle = r
			}
		}
	}
	if running < s.MaxRunning {
		return true
	}
	if idle != nil {
		idle.stop()
		return true
	}
	return running < 2*s.MaxRunning
}

// idle reports whether stopping r would leave nobody waiting: no request
// waits on it, and none came lately or it is well ahead of the last one,
// as a run is that a seek left behind.
func (r *run) idle(now time.Time) bool {
	quiet := now.Sub(r.wanted)
	return r.waiters == 0 && (quiet > busyFor || quiet > aheadQuiet && r.newest >= r.want+lookAhead)
}

func (r *run) ask(index int, now time.Time) {
	r.want = max(r.want, index)
	r.wanted = now
}

func (r *run) stop() {
	if !r.exited && !r.stopped {
		r.stopped = true
		r.cancel()
	}
}

// unstick stops the runs that finished no segment for stallAfter, as
// failed: requests waiting on one get its error, and once failedFor has
// passed a new run is tried. s.mu is held.
func (ss *session) unstick(now time.Time) {
	for _, r := range ss.runs {
		if !r.exited && !r.stopped && now.Sub(r.progressed) > stallAfter {
			slog.Warn("stream stalled", "file", filepath.Base(ss.src.Path), "variant", ss.src.Variant.Name, "segment", r.newest+1)
			r.err = errStalled
			r.stop()
		}
	}
}

// forget lets go of runs that ended, keeping a failure for failedFor.
func (ss *session) forget(now time.Time) {
	kept := ss.runs[:0]
	for _, r := range ss.runs {
		if !r.exited || r.err != nil && now.Sub(r.ended) < failedFor {
			kept = append(kept, r)
		}
	}
	clear(ss.runs[len(kept):])
	ss.runs = kept
}

func (ss *session) notify() {
	close(ss.changed)
	ss.changed = make(chan struct{})
}

func safeKey(key string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, key)
}

// limitedWriter keeps the first n bytes written to it.
type limitedWriter struct {
	w interface{ WriteString(string) (int, error) }
	n int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.n > 0 {
		k := min(len(p), l.n)
		l.w.WriteString(string(p[:k]))
		l.n -= k
	}
	return len(p), nil
}
