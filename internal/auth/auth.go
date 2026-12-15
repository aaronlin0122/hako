// Package auth owns accounts, login sessions and invites.
//
// Sessions are server-side: the browser holds a random token in an HttpOnly
// cookie and the database stores only its SHA-256 hash. Accounts are created
// by the local first-run setup (the admin) or by accepting an invite.
package auth

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/aaronlin0122/hako/internal/secret"
)

// Roles.
const (
	RoleAdmin  = "admin"
	RoleFriend = "friend"
)

// Each request that uses a session pushes its expiry out again, at most once
// an hour (see Lifetimes): a session in use ends at most that much before
// its lifetime after the last use, a one-day lifetime included. Invite and
// reset links last a fixed time.
const (
	renewInterval = time.Hour
	inviteTTL     = 7 * 24 * time.Hour
	resetTTL      = 24 * time.Hour
)

// User is an account as the rest of hako sees it.
type User struct {
	ID          int64
	Username    string
	DisplayName string
	Role        string
	// Permissions are what the account's roles let it do together.
	Permissions
	// Roles are the account's roles besides the base role every friend has.
	Roles []int64
	// QuotaOverride, when set, is the upload quota in place of the roles'.
	QuotaOverride *int64
	// BlurR18 is the user's choice to blur the covers of what is marked
	// R18 until they point at or tap one.
	BlurR18     bool
	Disabled    bool
	CreatedAt   time.Time
	LastLoginAt *time.Time
	// ActiveSessions and Passkeys are filled in by ListUsers only.
	ActiveSessions int
	Passkeys       int
	// Away says the request comes from the internet, not from this
	// computer, the home network or Tailscale. The API sets it per request.
	Away bool
}

// IsAdmin reports whether the user has the admin role.
func (u *User) IsAdmin() bool { return u.Role == RoleAdmin }

// Manages reports whether the user may use the admin's powers over what
// others made: the admin, at home. Away, the admin sees everything but
// changes only their own, as admin pages open only at home.
func (u *User) Manages() bool { return u.IsAdmin() && !u.Away }

// Kind is a kind of content a friend is let into on its own.
type Kind string

// The kinds of content.
const (
	KindAnime     Kind = "anime"
	KindResources Kind = "resources"
	KindManga     Kind = "manga"
	KindMusic     Kind = "music"
)

// Access is how far a friend may go with one kind of content.
type Access int

// Levels of access, each including the one before.
const (
	AccessNone Access = iota
	// AccessView lets them use it on the site: watch, read, listen.
	AccessView
	// AccessDownload also lets them have the files.
	AccessDownload
)

// Valid reports whether a is one of the levels.
func (a Access) Valid() bool { return a >= AccessNone && a <= AccessDownload }

// Can reports whether the user may go as far as a with kind k. The admin
// may do everything.
func (u *User) Can(k Kind, a Access) bool {
	if u.IsAdmin() {
		return true
	}
	switch k {
	case KindAnime:
		return u.Anime >= a
	case KindResources:
		return u.Resources >= a
	case KindManga:
		return u.Manga >= a
	case KindMusic:
		return u.Music >= a
	}
	return false
}

// clean keeps p within bounds: levels that exist, no negative quota.
func (p Permissions) clean() Permissions {
	if !p.Anime.Valid() {
		p.Anime = AccessNone
	}
	if !p.Resources.Valid() {
		p.Resources = AccessNone
	}
	if !p.Manga.Valid() {
		p.Manga = AccessNone
	}
	if !p.Music.Valid() {
		p.Music = AccessNone
	}
	p.UploadQuotaBytes = max(p.UploadQuotaBytes, 0)
	return p
}

// SeesR18 reports whether what is marked R18 is shown to the user.
func (u *User) SeesR18() bool { return u.IsAdmin() || u.R18 }

// Permissions are what a role lets a friend do, and what a friend may do
// by their roles together.
type Permissions struct {
	Anime     Access
	Resources Access
	Manga     Access
	Music     Access
	R18       bool
	CanUpload bool
	// UploadQuotaBytes is the most a friend may upload; 0 for no limit.
	UploadQuotaBytes int64
	// On their own uploads: make folders, rename, move and set categories;
	// delete to the trash; publish without review; make share links.
	CanOrganize bool
	CanTrash    bool
	SkipReview  bool
	CanShare    bool
}

// Service implements accounts, sessions and invites on top of the database.
type Service struct {
	db  *sql.DB
	box *secret.Box
	now func() time.Time

	dummyOnce sync.Once
	dummyHash string

	passkeyCeremonies ceremonies
	attempts          attempts
	// homePause is how long a wrong password or code from home waits
	// before its answer. Home is never locked out, so this is what slows
	// a device there that guesses.
	homePause time.Duration
}

// NewService returns a Service using db, sealing two-step verification keys
// with box.
func NewService(db *sql.DB, box *secret.Box) *Service {
	return &Service{db: db, box: box, now: time.Now, homePause: time.Second}
}

var usernameRe = regexp.MustCompile(`^[a-z0-9_]{3,32}$`)

func normalizeUsername(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if !usernameRe.MatchString(s) {
		return "", ErrInvalidUsername
	}
	return s, nil
}

func normalizeDisplayName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if n := utf8.RuneCountInString(s); n < 1 || n > 40 {
		return "", ErrInvalidDisplayName
	}
	return s, nil
}

// SetupRequired reports whether no account exists yet.
func (s *Service) SetupRequired(ctx context.Context) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n == 0, err
}

// Setup creates the first account, which is the admin. It fails once any
// account exists.
func (s *Service) Setup(ctx context.Context, username, displayName, password string) (*User, error) {
	username, err := normalizeUsername(username)
	if err != nil {
		return nil, err
	}
	displayName, err = normalizeDisplayName(displayName)
	if err != nil {
		return nil, err
	}
	if err := checkPasswordStrength(password); err != nil {
		return nil, err
	}
	hash, err := secret.HashPassword(ctx, password)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, ErrAlreadySetUp
	}
	id, err := insertUser(ctx, tx, username, displayName, hash, RoleAdmin, s.now())
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.userByID(ctx, id)
}

// Login checks a username and password and starts a session, or, when the
// account has two-step verification on, a challenge for LoginWithCode.
// Unknown, disabled and wrong-password accounts all fail with
// ErrInvalidCredentials after the same amount of work. From the internet,
// too many failures lock the address and the account name for a while
// (LockedError), and a wrong password says how many tries are left
// (WrongPasswordError).
func (s *Service) Login(ctx context.Context, username, password string, c Client) (*LoginResult, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	keys, err := s.lockKeys(ctx, c, username)
	if err != nil {
		return nil, err
	}
	done, err := s.checkLock(ctx, keys, c)
	if err != nil {
		return nil, err
	}
	defer done()
	id, hash, err := s.checkPassword(ctx, username, password)
	if errors.Is(err, ErrInvalidCredentials) && !c.Limited {
		s.pauseAtHome(ctx)
	}
	if errors.Is(err, ErrInvalidCredentials) && c.Limited {
		remaining, until, ferr := s.recordFailure(ctx, keys)
		if ferr != nil {
			return nil, ferr
		}
		if !until.IsZero() {
			return nil, &LockedError{Until: until}
		}
		return nil, &WrongPasswordError{Remaining: remaining}
	}
	if err != nil {
		return nil, err
	}
	// With two-step verification, failures are cleared only once the code
	// is right too, so knowing the password does not reset the count.
	st, err := s.TwoFactor(ctx, id)
	if err != nil {
		return nil, err
	}
	if st.Enabled {
		challenge, err := s.startChallenge(ctx, id)
		if err != nil {
			return nil, err
		}
		return &LoginResult{Challenge: challenge}, nil
	}
	if c.Limited {
		if err := s.clearFailures(ctx, keys); err != nil {
			return nil, err
		}
	}
	// Made only if the password checked is still the account's and the
	// second step still off: a login under way as the password changes, or
	// as two-step verification is turned on, must not outlast the sessions
	// that change ends.
	token, err := s.startSession(ctx, id, c, nil, `password_hash = ?
		AND NOT EXISTS (SELECT 1 FROM two_factor WHERE user_id = users.id AND enabled_at IS NOT NULL)`, hash)
	if err != nil {
		return nil, err
	}
	u, err := s.userByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &LoginResult{Token: token, User: u}, nil
}

// checkPassword returns the id of the enabled account with this username and
// password, and the hash it was checked against, or ErrInvalidCredentials.
func (s *Service) checkPassword(ctx context.Context, username, password string) (int64, string, error) {
	var (
		id       int64
		hash     string
		disabled sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT id, password_hash, disabled_at FROM users WHERE username = ?`, username,
	).Scan(&id, &hash, &disabled)
	if errors.Is(err, sql.ErrNoRows) {
		secret.VerifyPassword(ctx, password, s.dummy())
		return 0, "", ErrInvalidCredentials
	}
	if err != nil {
		return 0, "", err
	}
	ok, err := secret.VerifyPassword(ctx, password, hash)
	if err != nil {
		return 0, "", err
	}
	if !ok || disabled.Valid {
		return 0, "", ErrInvalidCredentials
	}
	return id, hash, nil
}

func (s *Service) dummy() string {
	s.dummyOnce.Do(func() {
		s.dummyHash, _ = secret.HashPassword(context.Background(), "hako-dummy-password-for-timing")
	})
	return s.dummyHash
}

// StartSession opens a new session for an enabled user and returns the
// cookie token: for an account whose password was just set, by setup, an
// invite or a reset link.
func (s *Service) StartSession(ctx context.Context, userID int64, c Client) (string, error) {
	return s.startSession(ctx, userID, c, nil, "1")
}

// startSession opens a session for userID if the account is enabled and
// the condition on its users row, with args, holds as the session is
// made. A login checks the account, then takes a moment before it starts
// the session; the condition says the account is still as it was checked.
// When it no longer is, it fails with ErrInvalidCredentials.
// A session signed in with a passkey names its credential in passkey, nil
// otherwise; it ends when the passkey is removed.
func (s *Service) startSession(ctx context.Context, userID int64, c Client, passkey []byte, cond string, args ...any) (string, error) {
	var role string
	if err := s.db.QueryRowContext(ctx, `SELECT role FROM users WHERE id = ?`, userID).Scan(&role); err != nil {
		return "", err
	}
	ttl, err := s.sessionTTL(ctx, role)
	if err != nil {
		return "", err
	}
	token, hash, err := secret.NewToken()
	if err != nil {
		return "", err
	}
	now := s.now()
	userAgent := c.UserAgent
	if len(userAgent) > 300 {
		userAgent = userAgent[:300]
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at, expires_at, user_agent, ip, passkey_id)
		 SELECT ?, id, ?, ?, ?, ?, ?, (SELECT id FROM passkeys WHERE credential_id = ?)
		 FROM users WHERE id = ? AND disabled_at IS NULL AND (`+cond+`)`,
		append([]any{hash, now.Unix(), now.Unix(), now.Add(ttl).Unix(), userAgent, c.IP, passkey, userID}, args...)...)
	if err != nil {
		return "", err
	}
	if n, err := res.RowsAffected(); err != nil {
		return "", err
	} else if n == 0 {
		return "", ErrInvalidCredentials
	}
	_, err = s.db.ExecContext(ctx, `UPDATE users SET last_login_at = ? WHERE id = ?`, now.Unix(), userID)
	return token, err
}

// Authenticate returns the user a session token belongs to, extending the
// session when it is due. It returns ErrNotAuthenticated for unknown,
// expired or disabled sessions.
func (s *Service) Authenticate(ctx context.Context, token string) (*User, error) {
	if token == "" {
		return nil, ErrNotAuthenticated
	}
	hash := secret.HashToken(token)
	var (
		sessionID, userID, lastSeen, expires int64
		role                                 string
		disabled                             sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT s.id, s.user_id, s.last_seen_at, s.expires_at, u.role, u.disabled_at
		 FROM sessions s JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = ?`, hash,
	).Scan(&sessionID, &userID, &lastSeen, &expires, &role, &disabled)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotAuthenticated
	}
	if err != nil {
		return nil, err
	}
	now := s.now()
	if now.Unix() >= expires || disabled.Valid {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, sessionID); err != nil {
			return nil, err
		}
		return nil, ErrNotAuthenticated
	}
	if now.Sub(time.Unix(lastSeen, 0)) >= renewInterval {
		ttl, err := s.sessionTTL(ctx, role)
		if err != nil {
			return nil, err
		}
		_, err = s.db.ExecContext(ctx,
			`UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE id = ?`,
			now.Unix(), now.Add(ttl).Unix(), sessionID)
		if err != nil {
			return nil, err
		}
	}
	return s.userByID(ctx, userID)
}

// Logout ends the session a token belongs to. Unknown tokens are ignored.
func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, secret.HashToken(token))
	return err
}

// ListUsers returns every account, admin first, with its number of active
// sessions.
func (s *Service) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, userSelect+`,
		(SELECT COUNT(*) FROM sessions s WHERE s.user_id = u.id AND s.expires_at > ?),
		(SELECT COUNT(*) FROM passkeys p WHERE p.user_id = u.id)
		`+userFrom[1:]+` ORDER BY u.role = 'admin' DESC, u.created_at`, s.now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows, true)
		if err != nil {
			return nil, err
		}
		out = append(out, *u)
	}
	return out, rows.Err()
}

// SetDisabled turns a friend account off or back on. Disabling ends all of
// its sessions.
func (s *Service) SetDisabled(ctx context.Context, userID int64, disabled bool) error {
	u, err := s.userByID(ctx, userID)
	if err != nil {
		return err
	}
	if u.IsAdmin() {
		return ErrCannotDisableAdmin
	}
	if !disabled {
		_, err := s.db.ExecContext(ctx, `UPDATE users SET disabled_at = NULL WHERE id = ?`, userID)
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE users SET disabled_at = ? WHERE id = ?`, s.now().Unix(), userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
		return err
	}
	if err := s.voidPasswordSteps(ctx, tx, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func insertUser(ctx context.Context, tx *sql.Tx, username, displayName, hash, role string, now time.Time) (int64, error) {
	res, err := tx.ExecContext(ctx,
		`INSERT INTO users (username, display_name, password_hash, role, created_at) VALUES (?, ?, ?, ?, ?)`,
		username, displayName, hash, role, now.Unix())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed: users.username") {
			return 0, ErrUsernameTaken
		}
		return 0, err
	}
	return res.LastInsertId()
}

// userSelect reads an account, users u, with what its roles let it do:
// queries add FROM userFrom.
const userSelect = `SELECT u.id, u.username, u.display_name, u.role, p.anime_access, p.resources_access, p.manga_access,
	p.music_access, p.can_r18, p.can_upload, p.upload_quota_bytes, p.can_organize, p.can_trash, p.skip_review, p.can_share,
	u.upload_quota_override, (SELECT group_concat(role_id) FROM user_roles WHERE user_id = u.id),
	u.blur_r18, u.disabled_at, u.created_at, u.last_login_at`

const userFrom = ` FROM users u JOIN user_permissions p ON p.user_id = u.id`

type scanner interface{ Scan(dest ...any) error }

func scanUser(r scanner, withSessions bool) (*User, error) {
	var (
		u                         User
		disabled, lastSeen, quota sql.NullInt64
		roles                     sql.NullString
		created                   int64
	)
	dest := []any{&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.Anime, &u.Resources, &u.Manga, &u.Music, &u.R18, &u.CanUpload,
		&u.UploadQuotaBytes, &u.CanOrganize, &u.CanTrash, &u.SkipReview, &u.CanShare, &quota, &roles,
		&u.BlurR18, &disabled, &created, &lastSeen}
	if withSessions {
		dest = append(dest, &u.ActiveSessions, &u.Passkeys)
	}
	if err := r.Scan(dest...); err != nil {
		return nil, err
	}
	u.Disabled = disabled.Valid
	if quota.Valid {
		u.QuotaOverride = &quota.Int64
	}
	u.Roles = idList(roles.String)
	if u.IsAdmin() {
		u.Permissions = all // whatever the roles say
	}
	u.CreatedAt = time.Unix(created, 0)
	if lastSeen.Valid {
		t := time.Unix(lastSeen.Int64, 0)
		u.LastLoginAt = &t
	}
	return &u, nil
}

// User returns one account.
func (s *Service) User(ctx context.Context, id int64) (*User, error) { return s.userByID(ctx, id) }

func (s *Service) userByID(ctx context.Context, id int64) (*User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx, userSelect+userFrom+` WHERE u.id = ?`, id), false)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	return u, err
}

// SetRoles gives a friend roles, in place of the ones they had, and sets
// or (nil) clears their own upload quota. The admin may do everything and
// has none.
func (s *Service) SetRoles(ctx context.Context, userID int64, roles []int64, quota *int64) (*User, error) {
	u, err := s.userByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u.IsAdmin() {
		return nil, ErrCannotChangeAdmin
	}
	if quota != nil && *quota < 0 {
		quota = nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE users SET upload_quota_override = ? WHERE id = ?`, quota, userID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_roles WHERE user_id = ?`, userID); err != nil {
		return nil, err
	}
	if err := giveRoles(ctx, tx, `INSERT INTO user_roles (user_id, role_id) VALUES (?, ?)`, userID, roles); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.userByID(ctx, userID)
}
