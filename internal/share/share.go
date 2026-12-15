// Package share makes share links: unguessable URLs that let someone without
// an account open one thing, optionally until a date and behind a password.
// Any module can share what it owns; the link only says what it opens.
package share

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/netip"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/secret"
)

// Errors shown to the user.
var (
	// ErrInvalid covers unknown, expired and revoked links alike, so a
	// visitor learns nothing about links that are not theirs.
	ErrInvalid          = apperr.New(apperr.NotFound, "share_invalid")
	ErrLocked           = apperr.New(apperr.Forbidden, "share_locked")
	ErrWrongPassword    = apperr.New(apperr.Forbidden, "share_wrong_password")
	ErrTooManyAttempts  = apperr.New(apperr.TooMany, "share_too_many_attempts")
	ErrPasswordTooLong  = apperr.New(apperr.Invalid, "share_password_too_long")
	ErrPasswordTooShort = apperr.New(apperr.Invalid, "share_password_too_short")
	ErrInvalidExpiry    = apperr.New(apperr.Invalid, "share_invalid_expiry")
	ErrLinkNotFound     = apperr.New(apperr.NotFound, "share_not_found")
	ErrPublicFixed      = apperr.New(apperr.Conflict, "share_public_fixed")
	ErrNoDownload       = apperr.New(apperr.Forbidden, "share_no_download")
	ErrTooManyLinks     = apperr.New(apperr.Conflict, "share_too_many_links").With("max", maxLinks)
	errUnknownKind      = errors.New("unknown share target kind")
)

// Kind is what sort of thing a link opens.
type Kind string

// What a link can open.
const (
	// KindResource opens one resource in the resource area.
	KindResource Kind = "resource"
	// KindManga opens one manga series.
	KindManga Kind = "manga"
	// KindAnime opens one anime work.
	KindAnime Kind = "anime"
)

// Target is the thing a link opens.
type Target struct {
	Kind Kind
	ID   int64
}

// Expiries offered when creating a link; 0 means it never expires.
var Expiries = map[string]time.Duration{
	"1d":    24 * time.Hour,
	"7d":    7 * 24 * time.Hour,
	"30d":   30 * 24 * time.Hour,
	"never": 0,
}

// Link is a share link.
type Link struct {
	ID int64
	// Token is what goes in the link's URL, kept sealed so it can be copied
	// again; empty for a link made before tokens were kept.
	Token       string
	Target      Target
	HasPassword bool
	// CanDownload is false for a link that lets its visitor read online
	// but not save the files.
	CanDownload bool
	CreatedBy   int64
	CreatedAt   time.Time
	ExpiresAt   *time.Time
	// Downloads made through the link, nil for a link made before they were
	// counted; and when the last one was.
	Downloads      *int
	LastDownloadAt *time.Time
	// Public marks the one lasting link of something made public.
	Public bool
	// Paused is a link its maker no longer lets open; List sets it.
	Paused bool
}

// A link's password, if it has one, is this many characters long.
const (
	MinPassword = 4
	MaxPassword = 64
)

// Wrong passwords lock the address that sends them, never the link: a
// friend with the password still gets in while a stranger guesses. Each
// address has freeAttempts tries per link; then it waits firstLock before
// the next, twice as long after each further wrong one, up to maxLock. Its
// record is forgotten a day after its last wrong password, or once it gets
// it right. An IPv6 address counts by its /56: a home or a rented server
// gets one /56 or more, and a /64 each would hand one guesser thousands of
// fresh starts.
const (
	freeAttempts  = 5
	firstLock     = time.Minute
	maxLock       = time.Hour
	failureMemory = 24 * time.Hour
	guesserPrefix = 56
)

// maxPerLink bounds the addresses remembered for one link, and maxRecords
// those for all: past either, the one that guessed longest ago is
// forgotten, so guesses from ever new addresses cannot fill the memory.
// While all of a link's are locked, a new address waits for that link
// alone: one guesser with many addresses must not lock every link.
const (
	maxPerLink = 2000
	maxRecords = 100000
)

// sweepEvery is how often records a day old are looked for.
const sweepEvery = time.Minute

// maxChecks is how many share passwords are checked at once: each takes
// one of the few password hashing slots logins also wait for, and guesses
// sent together must leave some for them.
const maxChecks = 2

// maxLinks is how many links one person may have open (not revoked, not
// expired) at once: far more than anyone shares by hand, and a bound on
// what a script with a friend's session can add.
const maxLinks = 1000

// Service stores share links.
type Service struct {
	db  *sql.DB
	box *secret.Box
	now func() time.Time

	mu       sync.Mutex
	failures map[failureKey]*failures
	perLink  map[int64]int // records in failures, by link
	swept    time.Time
	checks   chan struct{}
}

// failureKey is a link and an address.
type failureKey struct {
	link int64
	ip   string
}

// failures are the wrong passwords from one address for one link.
type failures struct {
	n     int
	last  time.Time
	until time.Time // locked until then
}

// NewService returns a Service using db, keeping tokens sealed with box.
func NewService(db *sql.DB, box *secret.Box) *Service {
	return &Service{db: db, box: box, now: time.Now, failures: map[failureKey]*failures{},
		perLink: map[int64]int{}, checks: make(chan struct{}, maxChecks)}
}

// Create makes a link to t that lasts expiry (a key of Expiries), with an
// optional password (none, or MinPassword to MaxPassword characters), that lets its visitor save the files if canDownload.
// The token goes into the URL; only its hash is looked up, and a sealed copy
// is kept for showing the link again.
func (s *Service) Create(ctx context.Context, createdBy int64, t Target, expiry, password string, canDownload bool) (string, *Link, error) {
	if t.Kind != KindResource && t.Kind != KindManga && t.Kind != KindAnime {
		return "", nil, errUnknownKind
	}
	d, ok := Expiries[expiry]
	if !ok {
		return "", nil, ErrInvalidExpiry
	}
	switch n := utf8.RuneCountInString(password); {
	case n > MaxPassword:
		return "", nil, ErrPasswordTooLong
	case n > 0 && n < MinPassword:
		return "", nil, ErrPasswordTooShort
	}
	var open int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM share_links
		WHERE created_by = ? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)`,
		createdBy, s.now().Unix()).Scan(&open); err != nil {
		return "", nil, err
	}
	if open >= maxLinks {
		return "", nil, ErrTooManyLinks
	}
	var pwHash sql.NullString
	if password != "" {
		h, err := secret.HashPassword(ctx, password)
		if err != nil {
			return "", nil, err
		}
		pwHash = sql.NullString{String: h, Valid: true}
	}
	l, err := s.insert(ctx, &Link{Target: t, HasPassword: pwHash.Valid, CanDownload: canDownload, CreatedBy: createdBy},
		d, pwHash)
	if err != nil {
		return "", nil, err
	}
	return l.Token, l, nil
}

// insert stores l, filling in its id, token and dates; d > 0 makes it
// expire then.
func (s *Service) insert(ctx context.Context, l *Link, d time.Duration, pwHash sql.NullString) (*Link, error) {
	token, hash, err := secret.NewToken()
	if err != nil {
		return nil, err
	}
	now := s.now()
	var expires sql.NullInt64
	if d > 0 {
		expires = sql.NullInt64{Int64: now.Add(d).Unix(), Valid: true}
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO share_links
		(token_hash, token_sealed, target_kind, target_id, password_hash, created_by, created_at, expires_at,
			can_download, public)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, hash, s.box.Seal([]byte(token)), l.Target.Kind, l.Target.ID, pwHash,
		l.CreatedBy, now.Unix(), expires, l.CanDownload, l.Public)
	if err != nil {
		return nil, err
	}
	l.ID, _ = res.LastInsertId()
	l.Token = token
	l.CreatedAt = time.Unix(now.Unix(), 0)
	l.ExpiresAt = unixOrNil(expires)
	return l, nil
}

// Change is what Update changes of a link; nil fields stay as they are.
type Change struct {
	// Expiry is a key of Expiries, counted from now.
	Expiry *string
	// Password replaces the link's password; "" takes it away.
	Password    *string
	CanDownload *bool
}

// Update changes a live link in place, so its address stays. A new
// password also ends what browsers kept from the old one. A public link
// only changes whether its visitors may save the files.
func (s *Service) Update(ctx context.Context, id int64, c Change) error {
	var public bool
	err := s.db.QueryRowContext(ctx, `SELECT public FROM share_links
		WHERE id = ? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)`, id, s.now().Unix()).Scan(&public)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrLinkNotFound
	}
	if err != nil {
		return err
	}
	if public && (c.Expiry != nil || c.Password != nil) {
		return ErrPublicFixed
	}
	set, args := []string{}, []any{}
	if c.Expiry != nil {
		d, ok := Expiries[*c.Expiry]
		if !ok {
			return ErrInvalidExpiry
		}
		var expires sql.NullInt64
		if d > 0 {
			expires = sql.NullInt64{Int64: s.now().Add(d).Unix(), Valid: true}
		}
		set, args = append(set, "expires_at = ?"), append(args, expires)
	}
	if c.Password != nil {
		var pwHash sql.NullString
		switch n := utf8.RuneCountInString(*c.Password); {
		case n > MaxPassword:
			return ErrPasswordTooLong
		case n > 0 && n < MinPassword:
			return ErrPasswordTooShort
		case n > 0:
			h, err := secret.HashPassword(ctx, *c.Password)
			if err != nil {
				return err
			}
			pwHash = sql.NullString{String: h, Valid: true}
		}
		set, args = append(set, "password_hash = ?"), append(args, pwHash)
	}
	if c.CanDownload != nil {
		set, args = append(set, "can_download = ?"), append(args, *c.CanDownload)
	}
	if len(set) == 0 {
		return nil
	}
	_, err = s.db.ExecContext(ctx, `UPDATE share_links SET `+strings.Join(set, ", ")+` WHERE id = ?`, append(args, id)...)
	return err
}

// MakePublic gives t its public link, one that never expires and needs no
// password, made by createdBy, that lets its visitors save the files if
// canDownload; t keeps the one it has.
func (s *Service) MakePublic(ctx context.Context, createdBy int64, t Target, canDownload bool) (*Link, error) {
	if l, err := s.Public(ctx, t); l != nil || err != nil {
		return l, err
	}
	l, err := s.insert(ctx, &Link{Target: t, CanDownload: canDownload, CreatedBy: createdBy, Public: true}, 0,
		sql.NullString{})
	// Made public at the same moment by another request: that link it is.
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		if pub, perr := s.Public(ctx, t); pub != nil || perr != nil {
			return pub, perr
		}
	}
	return l, err
}

// Public returns t's public link, nil when t is private.
func (s *Service) Public(ctx context.Context, t Target) (*Link, error) {
	links, err := s.List(ctx, Filter{Target: &t})
	if err != nil {
		return nil, err
	}
	for _, l := range links {
		if l.Public {
			return &l, nil
		}
	}
	return nil, nil
}

// MakePrivate revokes t's public link, if it has one.
func (s *Service) MakePrivate(ctx context.Context, t Target) error {
	_, err := s.db.ExecContext(ctx, `UPDATE share_links SET revoked_at = ?
		WHERE target_kind = ? AND target_id = ? AND public = 1 AND revoked_at IS NULL`, s.now().Unix(), t.Kind, t.ID)
	return err
}

type row struct {
	Link
	passwordHash string
}

// makerLets is true, for a link l joined to its maker u and what the
// maker may do p (makerJoin), while the maker lets it open: a link stops
// with its maker's account. Deleted, it takes its links along; disabled,
// no longer let make links, or no longer let use what it opens (download
// it, for a link that lets its guests download), or see it once it is
// marked R18, they wait until the maker is let in again.
var makerLets = fmt.Sprintf(`(u.disabled_at IS NULL AND (u.role = 'admin' OR (p.can_share = 1 AND CASE l.target_kind
	WHEN '%[1]s' THEN p.resources_access WHEN '%[2]s' THEN p.anime_access WHEN '%[3]s' THEN p.manga_access END
		>= CASE WHEN l.can_download THEN %[5]d ELSE %[4]d END
	AND (p.can_r18 = 1 OR NOT COALESCE(CASE l.target_kind
		WHEN '%[1]s' THEN (SELECT r18 FROM resources WHERE id = l.target_id)
		WHEN '%[2]s' THEN (SELECT r18 FROM works WHERE id = l.target_id)
		WHEN '%[3]s' THEN (SELECT r18 FROM manga WHERE id = l.target_id) END, 0)))))`,
	KindResource, KindAnime, KindManga, auth.AccessView, auth.AccessDownload)

// makerJoin joins a link l to its maker u and what they may do p.
const makerJoin = `JOIN users u ON u.id = l.created_by JOIN user_permissions p ON p.user_id = u.id`

func (s *Service) byToken(ctx context.Context, token string) (*row, error) {
	if token == "" || len(token) > 64 {
		return nil, ErrInvalid
	}
	r := &row{}
	var (
		pw              sql.NullString
		created         int64
		expires, revoke sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx, `SELECT l.id, l.target_kind, l.target_id, l.password_hash, l.can_download,
			l.created_by, l.created_at, l.expires_at, l.revoked_at
		FROM share_links l `+makerJoin+`
		WHERE l.token_hash = ? AND `+makerLets, secret.HashToken(token)).
		Scan(&r.ID, &r.Target.Kind, &r.Target.ID, &pw, &r.CanDownload, &r.CreatedBy, &created, &expires, &revoke)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvalid
	}
	if err != nil {
		return nil, err
	}
	if revoke.Valid || (expires.Valid && s.now().Unix() >= expires.Int64) {
		return nil, ErrInvalid
	}
	r.CreatedAt = time.Unix(created, 0)
	r.ExpiresAt = unixOrNil(expires)
	r.HasPassword = pw.Valid
	r.passwordHash = pw.String
	return r, nil
}

// grant is what the browser keeps after the password was right: derived
// from the stored password hash, so it cannot be made without the password
// and stops working if the link is replaced.
func grant(token, passwordHash string) string {
	sum := sha256.Sum256([]byte("hako share grant\x00" + token + "\x00" + passwordHash))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// Open returns the live link for token. A link with a password also needs
// the grant that Unlock handed out among grants, or it fails with ErrLocked.
func (s *Service) Open(ctx context.Context, token string, grants ...string) (*Link, error) {
	r, err := s.byToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if !r.HasPassword {
		return &r.Link, nil
	}
	want := []byte(grant(token, r.passwordHash))
	for _, g := range grants {
		if subtle.ConstantTimeCompare([]byte(g), want) == 1 {
			return &r.Link, nil
		}
	}
	return &r.Link, ErrLocked
}

// Unlock checks a link's password and returns the grant to keep in a cookie.
// Each address gets a few tries per link before it has to wait.
func (s *Service) Unlock(ctx context.Context, token, password, ip string) (string, error) {
	r, err := s.byToken(ctx, token)
	if err != nil {
		return "", err
	}
	if !r.HasPassword {
		return "", nil
	}
	key := failureKey{r.ID, Sender(ip)}
	if until, ok := s.reserve(key); !ok {
		return "", ErrTooManyAttempts.With("minutes", max(1, int(math.Ceil(until.Sub(s.now()).Minutes()))))
	}
	// A guess that could not be checked (the request was cut short) still
	// counts: one cut short on purpose must not clear the address's record.
	ok, err := s.check(ctx, password, r.passwordHash)
	if ok {
		s.release(key)
	}
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrWrongPassword
	}
	return grant(token, r.passwordHash), nil
}

// Sender is who sent a request, as guesses and downloads are counted: an
// IPv4 address, or an IPv6 address's /56.
func Sender(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	if a = a.Unmap(); a.Is4() {
		return a.String()
	}
	p, _ := a.Prefix(guesserPrefix)
	return p.String()
}

// check is secret.VerifyPassword, at most maxChecks at once.
func (s *Service) check(ctx context.Context, password, hash string) (bool, error) {
	select {
	case s.checks <- struct{}{}:
	case <-ctx.Done():
		return false, ctx.Err()
	}
	defer func() { <-s.checks }()
	return secret.VerifyPassword(ctx, password, hash)
}

// reserve counts a wrong password for key before the password is checked,
// so guesses sent together all count; release forgets them when it was
// right. False, with when the lock ends, while key is locked.
func (s *Service) reserve(key failureKey) (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	// Old records go, from every key: an address that never comes back
	// would otherwise stay for good.
	if now.Sub(s.swept) >= sweepEvery {
		s.swept = now
		for k, f := range s.failures {
			if now.Sub(f.last) > failureMemory && !now.Before(f.until) {
				s.forget(k)
			}
		}
	}
	f := s.failures[key]
	if f == nil {
		// Full of addresses still locked: a new one waits, rather than
		// one of them being let go to make room.
		if s.perLink[key.link] >= maxPerLink && !s.forgetOldest(now, func(k failureKey) bool { return k.link == key.link }) {
			return now.Add(firstLock), false
		}
		if len(s.failures) >= maxRecords && !s.forgetOldest(now, func(failureKey) bool { return true }) {
			return now.Add(firstLock), false
		}
		f = &failures{}
		s.failures[key] = f
		s.perLink[key.link]++
	}
	if now.Before(f.until) {
		return f.until, false
	}
	f.n++
	f.last = now
	if f.n >= freeAttempts {
		f.until = now.Add(min(firstLock<<min(f.n-freeAttempts, 16), maxLock))
	}
	return time.Time{}, true
}

// forgetOldest drops the record whose last wrong password is oldest, of
// those not locked now whose key among accepts, and reports whether there
// was one.
func (s *Service) forgetOldest(now time.Time, among func(failureKey) bool) bool {
	var (
		oldest failureKey
		at     time.Time
	)
	for k, f := range s.failures {
		if now.Before(f.until) || !among(k) {
			continue
		}
		if at.IsZero() || f.last.Before(at) {
			oldest, at = k, f.last
		}
	}
	if at.IsZero() {
		return false
	}
	s.forget(oldest)
	return true
}

// forget drops key's record, if it has one.
func (s *Service) forget(key failureKey) {
	if _, ok := s.failures[key]; !ok {
		return
	}
	delete(s.failures, key)
	if s.perLink[key.link]--; s.perLink[key.link] <= 0 {
		delete(s.perLink, key.link)
	}
}

// release forgets key's wrong passwords: the right one came.
func (s *Service) release(key failureKey) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forget(key)
}

// Filter narrows List: to links to Target, made by CreatedBy, or both; the
// zero Filter lists every link.
type Filter struct {
	Target    *Target
	CreatedBy int64
}

// List returns the live links f allows, newest first.
func (s *Service) List(ctx context.Context, f Filter) ([]Link, error) {
	where, args := `1`, []any{}
	if f.Target != nil {
		where, args = where+` AND l.target_kind = ? AND l.target_id = ?`, append(args, f.Target.Kind, f.Target.ID)
	}
	if f.CreatedBy != 0 {
		where, args = where+` AND l.created_by = ?`, append(args, f.CreatedBy)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT l.id, l.token_sealed, l.target_kind, l.target_id,
			l.password_hash IS NOT NULL, l.can_download, l.created_by, l.created_at, l.expires_at, l.downloads,
			l.last_download_at, l.public, NOT `+makerLets+`
		FROM share_links l `+makerJoin+`
		WHERE `+where+` AND l.revoked_at IS NULL AND (l.expires_at IS NULL OR l.expires_at > ?)
		ORDER BY l.created_at DESC, l.id DESC`, append(args, s.now().Unix())...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	links := []Link{}
	for rows.Next() {
		var l Link
		var (
			sealed                             []byte
			created                            int64
			expires, downloads, lastDownloadAt sql.NullInt64
		)
		if err := rows.Scan(&l.ID, &sealed, &l.Target.Kind, &l.Target.ID, &l.HasPassword, &l.CanDownload, &l.CreatedBy,
			&created, &expires, &downloads, &lastDownloadAt, &l.Public, &l.Paused); err != nil {
			return nil, err
		}
		if sealed != nil {
			// A token that no longer opens (the key was replaced) is as
			// good as one never kept: the link still works, it just cannot
			// be shown again.
			if plain, err := s.box.Open(sealed); err == nil {
				l.Token = string(plain)
			}
		}
		l.CreatedAt = time.Unix(created, 0)
		l.ExpiresAt = unixOrNil(expires)
		l.LastDownloadAt = unixOrNil(lastDownloadAt)
		if downloads.Valid {
			n := int(downloads.Int64)
			l.Downloads = &n
		}
		links = append(links, l)
	}
	return links, rows.Err()
}

// Get returns a link by id, live or not, for checking who may revoke it.
func (s *Service) Get(ctx context.Context, id int64) (*Link, error) {
	l := &Link{ID: id}
	var created int64
	err := s.db.QueryRowContext(ctx, `SELECT target_kind, target_id, password_hash IS NOT NULL, can_download, created_by,
			created_at, public
		FROM share_links WHERE id = ?`, id).Scan(&l.Target.Kind, &l.Target.ID, &l.HasPassword, &l.CanDownload,
		&l.CreatedBy, &created, &l.Public)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLinkNotFound
	}
	l.CreatedAt = time.Unix(created, 0)
	return l, err
}

// CountDownload notes a download made through link id.
func (s *Service) CountDownload(ctx context.Context, id int64) {
	if _, err := s.db.ExecContext(ctx, `UPDATE share_links SET downloads = downloads + 1, last_download_at = ?
		WHERE id = ?`, s.now().Unix(), id); err != nil {
		slog.Warn("share download not counted", "link", id, "err", err)
	}
}

func unixOrNil(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := time.Unix(v.Int64, 0)
	return &t
}

// Revoke ends a link at once.
func (s *Service) Revoke(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE share_links SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`,
		s.now().Unix(), id)
	return err
}

// DeleteFor removes every link to t, for when t is taken back from
// everyone. A deleted target's links go with its row.
func (s *Service) DeleteFor(ctx context.Context, t Target) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM share_links WHERE target_kind = ? AND target_id = ?`, t.Kind, t.ID)
	return err
}
