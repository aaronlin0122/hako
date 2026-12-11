package media

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
)

// ErrSegmentRange means a segment index past the end of the stream.
var ErrSegmentRange = apperr.New(apperr.NotFound, "segment_out_of_range")

// Streamer turns files into HLS segments on demand. Each (file, rendition,
// audio track) gets a session: one ffmpeg run writing segments into its own
// folder. A request for a segment the run will reach soon waits for it; a
// request far from the run (a seek) restarts ffmpeg there.
type Streamer struct {
	tools *Tools
	dir   string
	// MaxRunning caps the ffmpeg processes encoding at once; the least
	// recently used one is stopped to make room.
	MaxRunning int
	// IdleAfter is how long an unused session keeps its segments.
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
}

// lookAhead is how many segments past the newest finished one a request
// may be and still wait for the running ffmpeg instead of restarting it.
const lookAhead = 4

type session struct {
	src     StreamSource
	dir     string
	bounds  []float64
	lastUse time.Time

	done    map[int]string // finished segment → its file
	runs    int
	run     *run
	changed chan struct{} // closed and replaced whenever done or run changes
}

type run struct {
	first   int
	newest  int // newest finished segment, first-1 before any
	cancel  context.CancelFunc
	exited  bool
	err     error
	stopped bool // stopped on purpose; its exit is not an error
}

// NewStreamer keeps its segments under dir, which it empties first.
func NewStreamer(tools *Tools, dir string) (*Streamer, error) {
	if err := os.RemoveAll(dir); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Streamer{tools: tools, dir: dir, MaxRunning: 3, IdleAfter: 3 * time.Minute, sessions: map[string]*session{}}, nil
}

// Run removes idle sessions until ctx ends, then stops every ffmpeg.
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
			s.mu.Lock()
			for key, ss := range s.sessions {
				if time.Since(ss.lastUse) > s.IdleAfter {
					s.drop(key, ss)
				}
			}
			s.mu.Unlock()
		}
	}
}

// drop stops a session and deletes its segments. s.mu is held.
func (s *Streamer) drop(key string, ss *session) {
	if ss.run != nil && !ss.run.exited {
		ss.run.stopped = true
		ss.run.cancel()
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
		s.mu.Lock()
		ss := s.sessions[key]
		if ss == nil {
			// A folder per session, never reused: a dropped session's folder
			// is deleted a little later, possibly after the same key is back.
			s.opened++
			ss = &session{src: src, dir: filepath.Join(s.dir, fmt.Sprintf("%s-%d", safeKey(key), s.opened)),
				bounds: Boundaries(src.Info, src.Variant),
				done:   map[int]string{}, changed: make(chan struct{})}
			s.sessions[key] = ss
		}
		ss.lastUse = time.Now()
		if index < 0 || index >= len(ss.bounds) {
			s.mu.Unlock()
			return "", ErrSegmentRange
		}
		if path, ok := ss.done[index]; ok {
			s.mu.Unlock()
			return path, nil
		}
		r := ss.run
		switch {
		case r != nil && r.exited && r.err != nil && !r.stopped && index >= r.first && index <= r.newest+1:
			// ffmpeg failed on the way to this segment; retrying would fail the same way.
			s.mu.Unlock()
			return "", r.err
		case r == nil || r.exited || index < r.first || index > r.newest+lookAhead:
			if err := s.start(ss, index); err != nil {
				s.mu.Unlock()
				return "", err
			}
		}
		wait := ss.changed
		s.mu.Unlock()

		select {
		case <-wait:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}

// start (re)starts ffmpeg for ss at segment first. s.mu is held.
func (s *Streamer) start(ss *session, first int) error {
	if ss.run != nil && !ss.run.exited {
		ss.run.stopped = true
		ss.run.cancel()
	}
	s.makeRoom(ss)
	// Each run writes into its own folder, so a restart never rewrites a
	// segment that is already being served.
	ss.runs++
	dir := filepath.Join(ss.dir, strconv.Itoa(ss.runs))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &run{first: first, newest: first - 1, cancel: cancel}
	ss.run = r
	args := s.tools.segmentArgs(ss.src.Path, ss.src.Info, ss.src.Variant, ss.src.Audio, first, dir)
	cmd := exec.CommandContext(ctx, s.tools.FFmpeg, args...)
	hideWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return err
	}
	var stderr strings.Builder
	cmd.Stderr = &limitedWriter{w: &stderr, n: 4096}
	if err := cmd.Start(); err != nil {
		cancel()
		return err
	}
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			// Each line is "<n>.ts,<start>,<end>" for a finished segment.
			name, _, _ := strings.Cut(sc.Text(), ",")
			n, err := strconv.Atoi(strings.TrimSuffix(filepath.Base(name), ".ts"))
			if err != nil {
				continue
			}
			s.mu.Lock()
			ss.done[n] = filepath.Join(dir, strconv.Itoa(n)+".ts")
			if ss.run == r {
				r.newest = max(r.newest, n)
			}
			ss.notify()
			s.mu.Unlock()
		}
		err := cmd.Wait()
		cancel()
		s.mu.Lock()
		r.exited = true
		if err != nil && !r.stopped {
			r.err = fmt.Errorf("ffmpeg: %w: %s", err, lastLines(stderr.String(), 3))
			slog.Warn("stream failed", "file", filepath.Base(ss.src.Path), "variant", ss.src.Variant.Name, "err", r.err)
		}
		ss.notify()
		s.mu.Unlock()
	}()
	return nil
}

// makeRoom stops the least recently used other run when MaxRunning are
// already encoding. s.mu is held.
func (s *Streamer) makeRoom(keep *session) {
	var (
		running int
		oldest  *session
	)
	for _, ss := range s.sessions {
		if ss == keep || ss.run == nil || ss.run.exited || ss.run.stopped {
			continue
		}
		running++
		if oldest == nil || ss.lastUse.Before(oldest.lastUse) {
			oldest = ss
		}
	}
	if running >= s.MaxRunning && oldest != nil {
		oldest.run.stopped = true
		oldest.run.cancel()
	}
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
