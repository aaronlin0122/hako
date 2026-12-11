// Package update keeps hako.exe itself up to date: it looks for a newer
// release once a day and, when the admin asks, downloads hako.exe, checks it
// against the release's checksums.txt, puts it in place of the running one
// and has the service restarted on it.
package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
)

// DefaultAPIURL describes hako's newest release.
const DefaultAPIURL = "https://api.github.com/repos/aaronlin0122/hako/releases/latest"

// Asset is the release file that is hako.
const Asset = "hako.exe"

const checksumsAsset = "checksums.txt"

// How often to look for a new release, and how soon to retry after a failure.
const (
	checkEvery = 24 * time.Hour
	retryAfter = time.Hour
)

// Errors of an update.
var (
	ErrDownloadFailed = apperr.New(apperr.Upstream, "update_download_failed")
	ErrChecksum       = apperr.New(apperr.Upstream, "update_checksum_mismatch")
	ErrBusy           = apperr.New(apperr.Conflict, "update_busy")
	ErrNone           = apperr.New(apperr.Conflict, "update_none")
	ErrNotInstallable = apperr.New(apperr.Conflict, "update_not_installable")
	// ErrRolledBack means the last update did not start, and the version
	// before it was put back.
	ErrRolledBack = apperr.New(apperr.Upstream, "update_rolled_back")
)

// States of an update.
const (
	Idle        = "idle"
	Downloading = "downloading"
	Restarting  = "restarting" // the new hako.exe is in place; the service restarts on it
	Failed      = "failed"     // Error says why
)

// Status is what the admin sees.
type Status struct {
	State string
	// Current is the running version, Latest the newest release ("v1.2.3";
	// empty before the first check).
	Current, Latest string
	// URL is the newest release's page.
	URL string
	// Update is true when Latest is newer than Current.
	Update bool
	// Installable is true when hako can install it itself: it runs as the
	// Windows service, which can be restarted on the new file.
	Installable bool
	// Done and Total are the bytes of a download under way.
	Done, Total int64
	CheckedAt   time.Time
	Error       *apperr.Error
}

// Options configure a Manager.
type Options struct {
	// Current is the running version, e.g. "v1.2.3". Other values (a
	// development build) never look for updates.
	Current string
	// Exe is the running hako.exe, which an update replaces.
	Exe    string
	APIURL string
	Client *http.Client
	// Restart has the service restarted on the new file; previous is where
	// the old one was moved, to be put back if the new one does not start.
	// Nil when hako is not the service, so updates can only be offered.
	Restart func(previous string) error
}

// Manager looks for and installs updates.
type Manager struct {
	opts Options

	mu      sync.Mutex
	status  Status
	busy    bool
	release release
}

type release struct {
	Tag    string `json:"tag_name"`
	URL    string `json:"html_url"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func (r release) asset(name string) string {
	for _, a := range r.Assets {
		if a.Name == name {
			return a.URL
		}
	}
	return ""
}

// New returns a Manager. It cleans up after an earlier update, and notes
// one that was rolled back, but does nothing else until Run.
func New(opts Options) *Manager {
	if opts.APIURL == "" {
		opts.APIURL = DefaultAPIURL
	}
	if opts.Client == nil {
		opts.Client = &http.Client{Timeout: 30 * time.Minute}
	}
	m := &Manager{opts: opts}
	m.status = Status{State: Idle, Current: opts.Current, Installable: opts.Restart != nil}
	if m.cleanUp() {
		m.status.State, m.status.Error = Failed, ErrRolledBack
	}
	return m
}

// Status reports what is known about updates.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

// Run looks for a newer release now and once a day, until ctx ends.
func (m *Manager) Run(ctx context.Context) {
	if _, ok := parseVersion(m.opts.Current); !ok {
		return
	}
	for {
		next := checkEvery
		if err := m.Check(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("update check failed", "err", err)
			next = retryAfter
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(next):
		}
	}
}

// Check looks for a newer release now.
func (m *Manager) Check(ctx context.Context) error {
	if _, ok := parseVersion(m.opts.Current); !ok {
		return nil
	}
	r, err := m.latest(ctx)
	if err != nil {
		return errors.Join(ErrDownloadFailed, err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.release = r
	m.status.Latest, m.status.URL, m.status.CheckedAt = r.Tag, r.URL, time.Now()
	m.status.Update = newer(r.Tag, m.opts.Current) && r.asset(Asset) != "" && r.asset(checksumsAsset) != ""
	return nil
}

func (m *Manager) latest(ctx context.Context) (release, error) {
	var r release
	resp, err := m.get(ctx, m.opts.APIURL)
	if err != nil {
		return r, err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return r, err
	}
	if _, ok := parseVersion(r.Tag); !ok {
		return r, fmt.Errorf("release tag %q is not a version", r.Tag)
	}
	return r, nil
}

func (m *Manager) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "hako/"+m.opts.Current)
	resp, err := m.opts.Client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return resp, nil
}

// Install downloads the newest release in the background, puts it in place
// and restarts on it. The status says downloading once it returns.
func (m *Manager) Install(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case m.opts.Restart == nil:
		return ErrNotInstallable
	case m.busy:
		return ErrBusy
	case !m.status.Update:
		return ErrNone
	}
	m.busy = true
	m.status.State, m.status.Done, m.status.Total, m.status.Error = Downloading, 0, 0, nil
	r := m.release
	go func() {
		if err := m.install(context.WithoutCancel(ctx), r); err != nil {
			slog.Warn("update failed", "version", r.Tag, "err", err)
		}
	}()
	return nil
}

func (m *Manager) install(ctx context.Context, r release) (err error) {
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.busy = false
		m.status.Done, m.status.Total = 0, 0
		if err == nil {
			m.status.State = Restarting
			return
		}
		m.status.State = Failed
		if e, ok := apperr.From(err); ok {
			m.status.Error = e
		} else {
			m.status.Error = ErrDownloadFailed
		}
	}()

	sum, err := m.publishedChecksum(ctx, r.asset(checksumsAsset))
	if err != nil {
		return errors.Join(ErrDownloadFailed, err)
	}
	next := m.opts.Exe + ".new"
	defer os.Remove(next) // gone already once renamed
	if err := m.download(ctx, r.asset(Asset), next, sum); err != nil {
		return err
	}
	// Windows lets a running program be renamed, not replaced, so the old
	// file moves aside; it is removed on the next start.
	previous := oldName(m.opts.Exe)
	if err := os.Rename(m.opts.Exe, previous); err != nil {
		return err
	}
	if err := os.Rename(next, m.opts.Exe); err != nil {
		return errors.Join(err, os.Rename(previous, m.opts.Exe))
	}
	slog.Info("update in place, restarting", "version", r.Tag, "sha256", sum)
	if err := m.opts.Restart(previous); err != nil {
		return errors.Join(err, os.Rename(m.opts.Exe, next), os.Rename(previous, m.opts.Exe))
	}
	return nil
}

func (m *Manager) publishedChecksum(ctx context.Context, url string) (string, error) {
	resp, err := m.get(ctx, url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if f := strings.Fields(sc.Text()); len(f) == 2 && strings.TrimPrefix(f[1], "*") == Asset {
			return strings.ToLower(f[0]), nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("%s is not in %s", Asset, checksumsAsset)
}

// download saves url to path, hashing it on the way, and keeps it only if
// the hash is the published one.
func (m *Manager) download(ctx context.Context, url, path, want string) error {
	resp, err := m.get(ctx, url)
	if err != nil {
		return errors.Join(ErrDownloadFailed, err)
	}
	defer resp.Body.Close()
	m.mu.Lock()
	m.status.Total = resp.ContentLength
	m.mu.Unlock()

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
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

// oldName is where a replaced hako.exe waits to be removed.
func oldName(exe string) string {
	return strings.TrimSuffix(exe, ".exe") + ".old-" + time.Now().Format("20060102150405") + ".exe"
}

// FailedName is where a new hako.exe that did not start is moved when the
// old one is put back.
func FailedName(exe string) string {
	return strings.TrimSuffix(exe, ".exe") + ".failed-" + time.Now().Format("20060102150405") + ".exe"
}

// cleanUp removes what earlier updates left next to hako.exe (a file still
// running, such as the tray's, stays until a later start) and reports
// whether one of them was rolled back.
func (m *Manager) cleanUp() (rolledBack bool) {
	base := strings.TrimSuffix(m.opts.Exe, ".exe")
	for _, pattern := range []string{base + ".old-*.exe", base + ".failed-*.exe", m.opts.Exe + ".new"} {
		matches, _ := filepath.Glob(pattern)
		for _, p := range matches {
			if strings.Contains(p, ".failed-") {
				rolledBack = true
			}
			_ = os.Remove(p)
		}
	}
	return rolledBack
}

// parseVersion reads "v1.2.3".
func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 || !strings.HasPrefix(v, "v") {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// newer reports whether version a is newer than b.
func newer(a, b string) bool {
	va, ok := parseVersion(a)
	vb, ok2 := parseVersion(b)
	if !ok || !ok2 {
		return false
	}
	for i := range va {
		if va[i] != vb[i] {
			return va[i] > vb[i]
		}
	}
	return false
}
