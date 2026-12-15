// Package ffmpeg keeps ffmpeg.exe and ffprobe.exe next to hako.exe: it
// downloads them when they are missing and tells the admin when a newer
// build of the same release series is out. Builds come from BtbN's
// FFmpeg-Builds, checked against the SHA-256 list published with them.
package ffmpeg

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/media"
)

// Series is the ffmpeg release line hako is tested with. Updates stay within
// it; moving to a new series is a change to hako.
const Series = "9.1"

// DefaultBaseURL is where BtbN publishes its daily builds.
const DefaultBaseURL = "https://github.com/BtbN/FFmpeg-Builds/releases/download/latest/"

// Asset is the build hako installs: static, GPL (with NVENC and libx264).
const Asset = "ffmpeg-n" + Series + "-latest-win64-gpl-" + Series + ".zip"

// How often to look for a new build, and how soon to retry after a failure.
const (
	checkEvery = 24 * time.Hour
	retryAfter = time.Hour
	// listWait is how long the checksum list has to arrive.
	listWait = time.Minute
)

// Errors of an install.
var (
	ErrDownloadFailed = apperr.New(apperr.Upstream, "ffmpeg_download_failed")
	ErrChecksum       = apperr.New(apperr.Upstream, "ffmpeg_checksum_mismatch")
	ErrBusy           = apperr.New(apperr.Conflict, "ffmpeg_busy")
	// ErrSeriesGone means the builds no longer include Series: a newer hako
	// moves to the next one. What is installed keeps working.
	ErrSeriesGone = apperr.New(apperr.Upstream, "ffmpeg_series_gone")
)

// States of the programs.
const (
	Missing     = "missing"     // not installed; a download starts on its own
	Downloading = "downloading" // an install or update is under way
	Ready       = "ready"
	Failed      = "failed" // the last install failed; Error says why
)

// Status is what the admin sees.
type Status struct {
	State string
	// Version is what `ffmpeg -version` names, e.g. "n9.1-3-gabc1234".
	Version string
	// Done and Total are the bytes of a download under way.
	Done, Total int64
	// Update is true when a newer build of Series is out.
	Update    bool
	CheckedAt time.Time
	Error     *apperr.Error
}

// Options configure a Manager.
type Options struct {
	// Dir holds ffmpeg.exe and ffprobe.exe: hako.exe's own folder.
	Dir string
	// StateFile remembers which build is installed.
	StateFile string
	// WorkDir holds the download while it is checked.
	WorkDir string
	BaseURL string
	Client  *http.Client
	// Installed runs after a new build is in place.
	Installed func()
}

// Manager installs and updates the programs.
type Manager struct {
	opts Options

	mu     sync.Mutex
	status Status
	busy   bool
	// updates hands Run an update begin started, with the state before it.
	updates chan string
}

type state struct {
	Series   string `json:"series"`
	Checksum string `json:"checksum"`
}

// Program is the file name of a program in Dir.
func Program(name string) string { return name + ".exe" }

// New returns a Manager. It does nothing until Run.
func New(opts Options) *Manager {
	if opts.BaseURL == "" {
		opts.BaseURL = DefaultBaseURL
	}
	if opts.Client == nil {
		opts.Client = &http.Client{Timeout: 30 * time.Minute}
	}
	m := &Manager{opts: opts, updates: make(chan string, 1)}
	m.status.State = Missing
	if m.installed() {
		m.status.State = Ready
		m.status.Version = m.version()
	}
	return m
}

// Status reports the programs' state.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

// Run installs the programs when they are missing and checks for a newer
// build once a day, until ctx ends.
func (m *Manager) Run(ctx context.Context) {
	m.removeOld()
	for {
		next := checkEvery
		err := m.check(ctx)
		switch {
		case errors.Is(err, ErrSeriesGone):
			// Asking every hour will not bring it back.
			slog.Warn("ffmpeg check failed", "err", err)
			if !m.wait(ctx, checkEvery) {
				return
			}
			continue
		case err != nil && ctx.Err() == nil:
			slog.Warn("ffmpeg check failed", "err", err)
			next = retryAfter
		}
		if !m.installed() && ctx.Err() == nil {
			// Busy: an update asked for meanwhile installs it.
			if err := m.install(ctx); err != nil && ctx.Err() == nil && !errors.Is(err, ErrBusy) {
				slog.Warn("ffmpeg install failed", "err", err)
				next = retryAfter
			}
		}
		if !m.wait(ctx, next) {
			return
		}
	}
}

// wait sleeps for d, doing the updates asked for meanwhile, and reports
// false once ctx ends.
func (m *Manager) wait(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-timer.C:
			return true
		case previous := <-m.updates:
			if err := m.fetch(ctx, previous); err != nil && ctx.Err() == nil {
				slog.Warn("ffmpeg update failed", "err", err)
			}
		}
	}
}

// Update has Run install the newest build: within Run, a stop cuts it
// short and waits for it. The status says downloading once it returns.
func (m *Manager) Update() error {
	previous, ok := m.begin()
	if !ok {
		return ErrBusy
	}
	m.updates <- previous // begin lets one through at a time
	return nil
}

func (m *Manager) installed() bool {
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if _, err := os.Stat(filepath.Join(m.opts.Dir, Program(name))); err != nil {
			return false
		}
	}
	return true
}

func (m *Manager) readState() state {
	var st state
	if b, err := os.ReadFile(m.opts.StateFile); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

// check fetches the published checksum of the newest build.
func (m *Manager) check(ctx context.Context) error {
	sum, err := m.publishedChecksum(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if errors.Is(err, ErrSeriesGone) && !m.busy {
		m.status.Error = ErrSeriesGone
	} else if err == nil && m.status.Error == ErrSeriesGone {
		m.status.Error = nil
	}
	if err != nil {
		return err
	}
	m.status.CheckedAt = time.Now()
	st := m.readState()
	m.status.Update = m.installed() && (st.Series != Series || st.Checksum != sum)
	return nil
}

func (m *Manager) publishedChecksum(ctx context.Context) (string, error) {
	// A short list: an answer that stalls is given up on well before the
	// client's limit, which is for the download.
	ctx, cancel := context.WithTimeout(ctx, listWait)
	defer cancel()
	resp, err := m.get(ctx, "checksums.sha256")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if f := strings.Fields(sc.Text()); len(f) == 2 && f[1] == Asset {
			return strings.ToLower(f[0]), nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", ErrSeriesGone
}

func (m *Manager) get(ctx context.Context, name string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.opts.BaseURL+name, nil)
	if err != nil {
		return nil, err
	}
	resp, err := m.opts.Client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", name, resp.Status)
	}
	return resp, nil
}

// install downloads, checks and puts in place the newest build.
func (m *Manager) install(ctx context.Context) error {
	previous, ok := m.begin()
	if !ok {
		return ErrBusy
	}
	return m.fetch(ctx, previous)
}

// begin marks an install as under way, unless one already is, and returns
// the state before it.
func (m *Manager) begin() (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.busy {
		return "", false
	}
	m.busy = true
	previous := m.status.State
	m.status.State, m.status.Done, m.status.Total, m.status.Error = Downloading, 0, 0, nil
	return previous, true
}

// fetch does the install that begin started.
func (m *Manager) fetch(ctx context.Context, previous string) (err error) {
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.busy = false
		m.status.Done, m.status.Total = 0, 0
		switch {
		case err == nil:
			m.status.State, m.status.Update = Ready, false
			m.status.Version = m.version()
		case ctx.Err() != nil:
			m.status.State = previous
		default:
			// A failed update leaves the programs that were there.
			if previous != Ready || !m.installed() {
				m.status.State = Failed
			} else {
				m.status.State = Ready
			}
			if e, ok := apperr.From(err); ok {
				m.status.Error = e
			} else {
				m.status.Error = ErrDownloadFailed
			}
		}
	}()

	sum, err := m.publishedChecksum(ctx)
	if errors.Is(err, ErrSeriesGone) {
		return err
	} else if err != nil {
		return errors.Join(ErrDownloadFailed, err)
	}
	if err := os.MkdirAll(m.opts.WorkDir, 0o755); err != nil {
		return err
	}
	zipPath := filepath.Join(m.opts.WorkDir, Asset)
	defer os.Remove(zipPath)
	if err := m.download(ctx, zipPath, sum); err != nil {
		return err
	}
	if err := m.extract(zipPath); err != nil {
		return err
	}
	b, _ := json.Marshal(state{Series: Series, Checksum: sum})
	if err := os.WriteFile(m.opts.StateFile, b, 0o644); err != nil {
		return err
	}
	slog.Info("ffmpeg installed", "series", Series, "sha256", sum)
	if m.opts.Installed != nil {
		m.opts.Installed()
	}
	return nil
}

// download saves the asset to path, hashing it on the way, and keeps it
// only if the hash is the published one.
func (m *Manager) download(ctx context.Context, path, want string) error {
	resp, err := m.get(ctx, Asset)
	if err != nil {
		return errors.Join(ErrDownloadFailed, err)
	}
	defer resp.Body.Close()
	m.mu.Lock()
	m.status.Total = resp.ContentLength
	m.mu.Unlock()

	// A file left there may be held open by whoever left it; a new one is not.
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h, progressWriter{m}), resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return errors.Join(ErrDownloadFailed, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("%w: got %s, want %s", ErrChecksum, got, want)
	}
	return nil
}

type progressWriter struct{ m *Manager }

func (p progressWriter) Write(b []byte) (int, error) {
	p.m.mu.Lock()
	p.m.status.Done += int64(len(b))
	p.m.mu.Unlock()
	return len(b), nil
}

// extract takes bin/ffmpeg.exe and bin/ffprobe.exe out of the zip and swaps
// them in. Windows lets a running program be renamed, so the old files move
// aside while streams still use them and are removed on the next start.
// Both are unpacked before either is swapped, and a swap that fails puts
// the old program back, so hako is never left without one.
func (m *Manager) extract(zipPath string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return errors.Join(ErrDownloadFailed, err)
	}
	defer zr.Close()
	var dsts []string
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		file := Program(name)
		var entry *zip.File
		for _, f := range zr.File {
			if strings.HasSuffix(f.Name, "/bin/"+file) {
				entry = f
				break
			}
		}
		if entry == nil {
			return errors.Join(ErrDownloadFailed, fmt.Errorf("%s is not in the zip", file))
		}
		dst := filepath.Join(m.opts.Dir, file)
		if err := extractFile(entry, dst+".new"); err != nil {
			return err
		}
		dsts = append(dsts, dst)
	}
	// The two programs come from one build: one swapped in alone is put
	// back, so a failed update leaves the pair that worked.
	olds := map[string]string{}
	for _, dst := range dsts {
		old, err := swapIn(dst)
		if err != nil {
			for dst, old := range olds {
				err = errors.Join(err, swapBack(dst, old))
			}
			return err
		}
		olds[dst] = old
	}
	return nil
}

// swapIn moves dst+".new" to dst, the program there aside, and returns
// where that went; "" for none.
func swapIn(dst string) (string, error) {
	old := ""
	if _, err := os.Stat(dst); err == nil {
		old = oldName(dst)
		if err := rename(dst, old); err != nil {
			return "", err
		}
	}
	if err := rename(dst+".new", dst); err != nil {
		if old != "" {
			return "", errors.Join(err, rename(old, dst))
		}
		return "", err
	}
	return old, nil
}

// swapBack undoes swapIn.
func swapBack(dst, old string) error {
	if old == "" {
		return os.Remove(dst)
	}
	return rename(old, dst)
}

// rename tries again for a few seconds: on Windows a virus scanner holds a
// program it has just seen being written.
func rename(from, to string) error {
	var err error
	for try := range 10 {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(time.Duration(try+1) * 100 * time.Millisecond)
	}
	return err
}

func extractFile(entry *zip.File, dst string) error {
	r, err := entry.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, r); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}

// oldName is where a replaced program waits to be removed. Each gets its own
// name, as an older one may still be running.
func oldName(path string) string {
	return strings.TrimSuffix(path, ".exe") + ".old-" + time.Now().Format("20060102150405.000000000") + ".exe"
}

// removeOld removes programs replaced by earlier updates; one still running
// stays until the next start.
func (m *Manager) removeOld() {
	matches, _ := filepath.Glob(filepath.Join(m.opts.Dir, "ff*.old-*.exe"))
	for _, p := range matches {
		_ = os.Remove(p)
	}
	news, _ := filepath.Glob(filepath.Join(m.opts.Dir, "ff*.exe.new"))
	for _, p := range news {
		_ = os.Remove(p)
	}
}

func (m *Manager) version() string {
	return media.Version(filepath.Join(m.opts.Dir, Program("ffmpeg")))
}
