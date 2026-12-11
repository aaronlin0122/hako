// Package update keeps hako.exe itself up to date: it looks for a newer
// release once a day and, when the admin asks, downloads hako.exe, checks it
// against the release's checksums.txt, puts it in place of the running one
// and restarts on it. hako's repository is private, so GitHub answers only
// with a token the admin gives (read access to its contents).
package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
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
	"github.com/aaronlin0122/hako/internal/secret"
)

// DefaultAPIURL describes hako's newest release.
const DefaultAPIURL = "https://api.github.com/repos/aaronlin0122/hako/releases/latest"

// Asset is the release file that is hako.
const Asset = "hako.exe"

const checksumsAsset = "checksums.txt"

// Settings rows that keep the token, sealed, and when it expires.
const (
	tokenSetting   = "github_token"
	expirySetting  = "github_token_expires"
	expiryHeader   = "Github-Authentication-Token-Expiration"
	tokenWarnAhead = 14 * 24 * time.Hour
)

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
	ErrTokenRejected  = apperr.New(apperr.Invalid, "update_token_rejected")
	// ErrRolledBack means the last update did not start, and the version
	// before it was put back.
	ErrRolledBack = apperr.New(apperr.Upstream, "update_rolled_back")
)

// States of an update.
const (
	Idle        = "idle"
	Downloading = "downloading"
	Waiting     = "waiting"    // downloaded; waits until nobody is watching or transferring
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
	// TokenSet is true when the admin gave a token; TokenExpires is when it
	// stops working (zero when it does not say).
	TokenSet     bool
	TokenExpires time.Time
	// TokenNeeded is true when GitHub did not show the releases: there is
	// no token, or it no longer works.
	TokenNeeded bool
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
	// DB keeps the token, sealed with Box.
	DB  *sql.DB
	Box *secret.Box
	// Prepare runs once the new file is downloaded and checked, before it
	// is put in place (a backup of the database); an error stops the update.
	Prepare func(ctx context.Context) error
	// Active is how many people are watching or transferring files; an
	// update waits until it is 0 unless told to go now. Nil never waits.
	Active func() int
	// Restart has hako restarted on the new file; previous is where the old
	// one was moved, to be put back if the new one does not start.
	Restart func(previous string) error
}

// Manager looks for and installs updates.
type Manager struct {
	opts Options

	mu      sync.Mutex
	status  Status
	busy    bool
	release release
	// skip, while an update waits, ends the wait when closed.
	skip chan struct{}
}

// waitPoll is how often a waiting update looks again.
var waitPoll = 15 * time.Second

type release struct {
	Tag string `json:"tag_name"`
	URL string `json:"html_url"`
	// Assets are fetched through the API, which takes the token; the
	// browser download URLs do not.
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"url"`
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
	m.status = Status{State: Idle, Current: opts.Current}
	if m.cleanUp() {
		m.status.State, m.status.Error = Failed, ErrRolledBack
	}
	return m
}

// Status reports what is known about updates.
func (m *Manager) Status(ctx context.Context) Status {
	token, expires := m.token(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.status
	st.TokenSet, st.TokenExpires = token != "", expires
	return st
}

// TokenExpiring reports whether the token stops working within two weeks.
func (s Status) TokenExpiring(now time.Time) bool {
	return s.TokenSet && !s.TokenExpires.IsZero() && s.TokenExpires.Sub(now) < tokenWarnAhead
}

func (m *Manager) token(ctx context.Context) (string, time.Time) {
	var stored, expires string
	if err := m.opts.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, tokenSetting).Scan(&stored); err != nil {
		return "", time.Time{}
	}
	sealed, err := base64.StdEncoding.DecodeString(stored)
	if err != nil {
		return "", time.Time{}
	}
	plain, err := m.opts.Box.Open(sealed)
	if err != nil {
		return "", time.Time{}
	}
	_ = m.opts.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, expirySetting).Scan(&expires)
	t, _ := time.Parse(time.RFC3339, expires)
	return string(plain), t
}

// SetToken checks token with GitHub and keeps it, then looks for a newer
// release with it; an empty token removes it.
func (m *Manager) SetToken(ctx context.Context, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		_, err := m.opts.DB.ExecContext(ctx, `DELETE FROM settings WHERE key IN (?, ?)`, tokenSetting, expirySetting)
		return err
	}
	r, expires, err := m.latest(ctx, token)
	if err != nil {
		if errors.Is(err, errNotShown) {
			return ErrTokenRejected
		}
		return errors.Join(ErrDownloadFailed, err)
	}
	tx, err := m.opts.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	set := `INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`
	if _, err := tx.ExecContext(ctx, set, tokenSetting, base64.StdEncoding.EncodeToString(m.opts.Box.Seal([]byte(token)))); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, expirySetting); err != nil {
		return err
	}
	if !expires.IsZero() {
		if _, err := tx.ExecContext(ctx, set, expirySetting, expires.UTC().Format(time.RFC3339)); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	m.found(r)
	return nil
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
	token, _ := m.token(ctx)
	r, expires, err := m.latest(ctx, token)
	m.mu.Lock()
	m.status.TokenNeeded = errors.Is(err, errNotShown)
	m.mu.Unlock()
	if err != nil {
		if errors.Is(err, errNotShown) {
			return nil // the settings page asks for a token
		}
		return errors.Join(ErrDownloadFailed, err)
	}
	if !expires.IsZero() {
		_, _ = m.opts.DB.ExecContext(ctx, `UPDATE settings SET value = ? WHERE key = ?`,
			expires.UTC().Format(time.RFC3339), expirySetting)
	}
	m.found(r)
	return nil
}

func (m *Manager) found(r release) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.release = r
	m.status.TokenNeeded = false
	m.status.Latest, m.status.URL, m.status.CheckedAt = r.Tag, r.URL, time.Now()
	m.status.Update = newer(r.Tag, m.opts.Current) && r.asset(Asset) != "" && r.asset(checksumsAsset) != ""
}

// errNotShown is GitHub's answer to a request for a private repository
// without a token that may read it.
var errNotShown = errors.New("GitHub did not show the repository")

// latest returns the newest release, and when the token expires if GitHub
// says.
func (m *Manager) latest(ctx context.Context, token string) (release, time.Time, error) {
	var r release
	resp, err := m.get(ctx, m.opts.APIURL, token, "application/vnd.github+json")
	if err != nil {
		return r, time.Time{}, err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return r, time.Time{}, err
	}
	if _, ok := parseVersion(r.Tag); !ok {
		return r, time.Time{}, fmt.Errorf("release tag %q is not a version", r.Tag)
	}
	return r, parseExpiry(resp.Header.Get(expiryHeader)), nil
}

// parseExpiry reads GitHub's token expiry header, e.g.
// "2027-01-10 08:00:00 UTC" or "2027-01-10 08:00:00 -0800".
func parseExpiry(v string) time.Time {
	for _, layout := range []string{"2006-01-02 15:04:05 MST", "2006-01-02 15:04:05 -0700"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t
		}
	}
	return time.Time{}
}

func (m *Manager) get(ctx context.Context, url, token, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "hako/"+m.opts.Current)
	if token != "" {
		// Go drops it when GitHub redirects a download to its file storage,
		// which takes a signed URL instead.
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := m.opts.Client.Do(req)
	if err != nil {
		return nil, err
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return resp, nil
	case http.StatusNotFound, http.StatusUnauthorized, http.StatusForbidden:
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s: %w", url, resp.Status, errNotShown)
	default:
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
}

// Install downloads the newest release in the background, waits until
// nobody is watching or transferring (unless now), puts it in place and
// restarts on it. The status says downloading once it returns. With now, an
// update that already waits goes ahead at once.
func (m *Manager) Install(ctx context.Context, now bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case m.busy && now && m.skip != nil:
		close(m.skip)
		m.skip = nil
		return nil
	case m.busy:
		return ErrBusy
	case !m.status.Update:
		return ErrNone
	}
	m.busy = true
	m.status.State, m.status.Done, m.status.Total, m.status.Error = Downloading, 0, 0, nil
	r := m.release
	token, _ := m.token(ctx)
	skip := make(chan struct{})
	if now {
		close(skip)
	} else {
		m.skip = skip
	}
	go func() {
		if err := m.install(context.WithoutCancel(ctx), r, token, skip); err != nil {
			slog.Warn("update failed", "version", r.Tag, "err", err)
		}
	}()
	return nil
}

func (m *Manager) install(ctx context.Context, r release, token string, skip <-chan struct{}) (err error) {
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.busy, m.skip = false, nil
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

	sum, err := m.publishedChecksum(ctx, r.asset(checksumsAsset), token)
	if err != nil {
		return errors.Join(ErrDownloadFailed, err)
	}
	next := m.opts.Exe + ".new"
	defer os.Remove(next) // gone already once renamed
	if err := m.download(ctx, r.asset(Asset), token, next, sum); err != nil {
		return err
	}
	m.waitIdle(ctx, skip)
	if m.opts.Prepare != nil {
		if err := m.opts.Prepare(ctx); err != nil {
			return err
		}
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

// waitIdle returns once nobody is watching or transferring, or skip closes.
func (m *Manager) waitIdle(ctx context.Context, skip <-chan struct{}) {
	if m.opts.Active == nil {
		return
	}
	tick := time.NewTicker(waitPoll)
	defer tick.Stop()
	for m.opts.Active() > 0 {
		select {
		case <-skip:
			return
		default:
		}
		m.mu.Lock()
		m.status.State, m.status.Done, m.status.Total = Waiting, 0, 0
		m.mu.Unlock()
		select {
		case <-skip:
			return
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (m *Manager) publishedChecksum(ctx context.Context, url, token string) (string, error) {
	resp, err := m.get(ctx, url, token, "application/octet-stream")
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
func (m *Manager) download(ctx context.Context, url, token, path, want string) error {
	resp, err := m.get(ctx, url, token, "application/octet-stream")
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
