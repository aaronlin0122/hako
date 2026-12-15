// Package update keeps hako.exe itself up to date: it looks for a newer
// release once a day and, when the admin asks, downloads hako.exe, checks it
// against the release's checksums.txt, puts it in place of the running one
// and restarts on it. hako's repository is private, so GitHub answers only
// with a token the admin gives (read access to its contents).
package update

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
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

// How long GitHub has to describe the newest release, and the most read of
// it: one release's notes and assets are a few kilobytes.
const (
	releaseWait = time.Minute
	maxRelease  = 4 << 20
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
	// ErrDoesNotStart: the downloaded hako.exe did not run, or said it is
	// another version; it was not put in place.
	ErrDoesNotStart = apperr.New(apperr.Upstream, "update_does_not_start")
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
	// Check runs the downloaded file at path, which must say it is version
	// tag; an error stops the update. Nil checks nothing.
	Check func(ctx context.Context, path, tag string) error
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
	m.status.Update = Newer(r.Tag, m.opts.Current) && r.asset(Asset) != "" && r.asset(checksumsAsset) != ""
}

// errNotShown is GitHub's answer to a request for a private repository
// without a token that may read it.
var errNotShown = errors.New("GitHub did not show the repository")

// latest returns the newest release, and when the token expires if GitHub
// says.
func (m *Manager) latest(ctx context.Context, token string) (release, time.Time, error) {
	var r release
	// A short answer: one that stalls is given up on well before the
	// client's limit, which is for the download.
	ctx, cancel := context.WithTimeout(ctx, releaseWait)
	defer cancel()
	resp, err := m.get(ctx, m.opts.APIURL, token, "application/vnd.github+json")
	if err != nil {
		return r, time.Time{}, err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxRelease)).Decode(&r); err != nil {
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

// Newer reports whether version a is newer than b.
func Newer(a, b string) bool {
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
