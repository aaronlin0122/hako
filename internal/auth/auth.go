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
// a day (see Lifetimes). Invite and reset links last a fixed time.
const (
	renewInterval = 24 * time.Hour
	inviteTTL     = 7 * 24 * time.Hour
	resetTTL      = 24 * time.Hour
)

// User is an account as the rest of hako sees it.
type User struct {
	ID               int64
	Username         string
	DisplayName      string
	Role             string
	CanWatchAnime    bool
	CanUpload        bool
	UploadQuotaBytes int64
	Disabled         bool
	CreatedAt        time.Time
	LastLoginAt      *time.Time
	// ActiveSessions is filled in by ListUsers only.
	ActiveSessions int
}

// IsAdmin reports whether the user has the admin role.
func (u *User) IsAdmin() bool { return u.Role == RoleAdmin }

// Permissions are what an invite grants to the account created from it.
type Permissions struct {
	CanWatchAnime    bool
	CanUpload        bool
	UploadQuotaBytes int64
}

// Invite is a one-time link that lets a friend create an account.
type Invite struct {
	ID          int64
	Note        string
	Permissions Permissions
	CreatedBy   string
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

// Service implements accounts, sessions and invites on top of the database.
type Service struct {
	db  *sql.DB
	box *secret.Box
	now func() time.Time

	dummyOnce sync.Once
	dummyHash string

	passkeyCeremonies ceremonies
}

// NewService returns a Service using db, sealing two-step verification keys
// with box.
func NewService(db *sql.DB, box *secret.Box) *Service {
	return &Service{db: db, box: box, now: time.Now}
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
	hash, err := secret.HashPassword(password)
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
	id, err := insertUser(ctx, tx, username, displayName, hash, RoleAdmin,
		Permissions{CanWatchAnime: true, CanUpload: true}, s.now())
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
	keys := lockKeys(c, username)
	if err := s.checkLock(ctx, keys, c); err != nil {
		return nil, err
	}
	id, err := s.checkPassword(ctx, username, password)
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
	token, err := s.StartSession(ctx, id, c)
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
// password, or ErrInvalidCredentials.
func (s *Service) checkPassword(ctx context.Context, username, password string) (int64, error) {
	var (
		id       int64
		hash     string
		disabled sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT id, password_hash, disabled_at FROM users WHERE username = ?`, username,
	).Scan(&id, &hash, &disabled)
	if errors.Is(err, sql.ErrNoRows) {
		secret.VerifyPassword(password, s.dummy())
		return 0, ErrInvalidCredentials
	}
	if err != nil {
		return 0, err
	}
	ok, err := secret.VerifyPassword(password, hash)
	if err != nil {
		return 0, err
	}
	if !ok || disabled.Valid {
		return 0, ErrInvalidCredentials
	}
	return id, nil
}

func (s *Service) dummy() string {
	s.dummyOnce.Do(func() {
		s.dummyHash, _ = secret.HashPassword("hako-dummy-password-for-timing")
	})
	return s.dummyHash
}

// StartSession opens a new session for an existing user and returns the
// cookie token. Login, setup and accepting an invite all end here.
func (s *Service) StartSession(ctx context.Context, userID int64, c Client) (string, error) {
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
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at, expires_at, user_agent, ip)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		hash, userID, now.Unix(), now.Unix(), now.Add(ttl).Unix(), userAgent, c.IP)
	if err != nil {
		return "", err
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

// CreateInvite makes a one-time invite link valid for seven days. It returns
// the token that goes into the link.
func (s *Service) CreateInvite(ctx context.Context, createdBy int64, note string, p Permissions) (string, *Invite, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 40 {
		return "", nil, ErrInvalidNote
	}
	if p.UploadQuotaBytes < 0 {
		p.UploadQuotaBytes = 0
	}
	token, hash, err := secret.NewToken()
	if err != nil {
		return "", nil, err
	}
	now := s.now()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO invites (token_hash, note, can_watch_anime, can_upload, upload_quota_bytes, created_by, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		hash, note, p.CanWatchAnime, p.CanUpload, p.UploadQuotaBytes, createdBy, now.Unix(), now.Add(inviteTTL).Unix())
	if err != nil {
		return "", nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return "", nil, err
	}
	inv, err := s.inviteWhere(ctx, `i.id = ?`, id)
	return token, inv, err
}

// PendingInvites lists invites that are neither used, revoked nor expired.
func (s *Service) PendingInvites(ctx context.Context) ([]Invite, error) {
	rows, err := s.db.QueryContext(ctx, inviteSelect+
		` WHERE i.used_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > ? ORDER BY i.created_at DESC`,
		s.now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Invite
	for rows.Next() {
		inv, err := scanInvite(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *inv)
	}
	return out, rows.Err()
}

// RevokeInvite makes a pending invite unusable.
func (s *Service) RevokeInvite(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE invites SET revoked_at = ? WHERE id = ? AND used_at IS NULL AND revoked_at IS NULL`,
		s.now().Unix(), id)
	return err
}

// LookupInvite returns a usable invite by its link token, or ErrInviteInvalid.
// The reason an invite is unusable (expired, used, revoked, never existed) is
// deliberately not revealed.
func (s *Service) LookupInvite(ctx context.Context, token string) (*Invite, error) {
	inv, err := s.inviteWhere(ctx,
		`i.token_hash = ? AND i.used_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > ?`,
		secret.HashToken(token), s.now().Unix())
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInviteInvalid
	}
	return inv, err
}

// AcceptInvite creates a friend account from an invite and uses it up.
func (s *Service) AcceptInvite(ctx context.Context, token, username, displayName, password string) (*User, error) {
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
	hash, err := secret.HashPassword(password)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	now := s.now()
	var (
		inviteID int64
		p        Permissions
	)
	err = tx.QueryRowContext(ctx,
		`SELECT id, can_watch_anime, can_upload, upload_quota_bytes FROM invites
		 WHERE token_hash = ? AND used_at IS NULL AND revoked_at IS NULL AND expires_at > ?`,
		secret.HashToken(token), now.Unix(),
	).Scan(&inviteID, &p.CanWatchAnime, &p.CanUpload, &p.UploadQuotaBytes)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInviteInvalid
	}
	if err != nil {
		return nil, err
	}
	var taken int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE username = ?`, username).Scan(&taken); err != nil {
		return nil, err
	}
	if taken > 0 {
		return nil, ErrUsernameTaken
	}
	userID, err := insertUser(ctx, tx, username, displayName, hash, RoleFriend, p, now)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE invites SET used_at = ?, used_by = ? WHERE id = ?`, now.Unix(), userID, inviteID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.userByID(ctx, userID)
}

// ListUsers returns every account, admin first, with its number of active
// sessions.
func (s *Service) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, userSelect+`,
		(SELECT COUNT(*) FROM sessions s WHERE s.user_id = u.id AND s.expires_at > ?)
		FROM users u ORDER BY u.role = 'admin' DESC, u.created_at`, s.now().Unix())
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
	return tx.Commit()
}

func insertUser(ctx context.Context, tx *sql.Tx, username, displayName, hash, role string, p Permissions, now time.Time) (int64, error) {
	res, err := tx.ExecContext(ctx,
		`INSERT INTO users (username, display_name, password_hash, role, can_watch_anime, can_upload, upload_quota_bytes, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		username, displayName, hash, role, p.CanWatchAnime, p.CanUpload, p.UploadQuotaBytes, now.Unix())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed: users.username") {
			return 0, ErrUsernameTaken
		}
		return 0, err
	}
	return res.LastInsertId()
}

const userSelect = `SELECT u.id, u.username, u.display_name, u.role, u.can_watch_anime, u.can_upload,
	u.upload_quota_bytes, u.disabled_at, u.created_at, u.last_login_at`

type scanner interface{ Scan(dest ...any) error }

func scanUser(r scanner, withSessions bool) (*User, error) {
	var (
		u                  User
		disabled, lastSeen sql.NullInt64
		created            int64
	)
	dest := []any{&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.CanWatchAnime, &u.CanUpload,
		&u.UploadQuotaBytes, &disabled, &created, &lastSeen}
	if withSessions {
		dest = append(dest, &u.ActiveSessions)
	}
	if err := r.Scan(dest...); err != nil {
		return nil, err
	}
	u.Disabled = disabled.Valid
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
	u, err := scanUser(s.db.QueryRowContext(ctx, userSelect+` FROM users u WHERE u.id = ?`, id), false)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	return u, err
}

const inviteSelect = `SELECT i.id, i.note, i.can_watch_anime, i.can_upload, i.upload_quota_bytes,
	u.display_name, i.created_at, i.expires_at
	FROM invites i JOIN users u ON u.id = i.created_by`

func scanInvite(r scanner) (*Invite, error) {
	var (
		inv              Invite
		created, expires int64
	)
	if err := r.Scan(&inv.ID, &inv.Note, &inv.Permissions.CanWatchAnime, &inv.Permissions.CanUpload,
		&inv.Permissions.UploadQuotaBytes, &inv.CreatedBy, &created, &expires); err != nil {
		return nil, err
	}
	inv.CreatedAt = time.Unix(created, 0)
	inv.ExpiresAt = time.Unix(expires, 0)
	return &inv, nil
}

func (s *Service) inviteWhere(ctx context.Context, where string, args ...any) (*Invite, error) {
	return scanInvite(s.db.QueryRowContext(ctx, inviteSelect+` WHERE `+where, args...))
}

// SetPermissions changes what a friend may do. The admin keeps every
// permission.
func (s *Service) SetPermissions(ctx context.Context, userID int64, p Permissions) (*User, error) {
	u, err := s.userByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u.IsAdmin() {
		return nil, ErrCannotChangeAdmin
	}
	if p.UploadQuotaBytes < 0 {
		p.UploadQuotaBytes = 0
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE users SET can_watch_anime = ?, can_upload = ?, upload_quota_bytes = ?
		WHERE id = ?`, p.CanWatchAnime, p.CanUpload, p.UploadQuotaBytes, userID); err != nil {
		return nil, err
	}
	return s.userByID(ctx, userID)
}

// CreatePasswordReset makes a one-time link, valid for a day, that lets a
// user choose a new password. Earlier unused links for the user stop
// working. It returns the token that goes into the link.
func (s *Service) CreatePasswordReset(ctx context.Context, createdBy, userID int64) (string, time.Time, error) {
	if _, err := s.userByID(ctx, userID); err != nil {
		return "", time.Time{}, err
	}
	token, hash, err := secret.NewToken()
	if err != nil {
		return "", time.Time{}, err
	}
	now := s.now()
	expires := now.Add(resetTTL)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", time.Time{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE password_resets SET used_at = ? WHERE user_id = ? AND used_at IS NULL`,
		now.Unix(), userID); err != nil {
		return "", time.Time{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO password_resets (token_hash, user_id, created_by, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?)`, hash, userID, createdBy, now.Unix(), expires.Unix()); err != nil {
		return "", time.Time{}, err
	}
	return token, time.Unix(expires.Unix(), 0), tx.Commit()
}

// LookupPasswordReset returns the user a usable reset link is for, or
// ErrResetInvalid without saying why it is not usable.
func (s *Service) LookupPasswordReset(ctx context.Context, token string) (*User, error) {
	var userID int64
	err := s.db.QueryRowContext(ctx, `SELECT user_id FROM password_resets
		WHERE token_hash = ? AND used_at IS NULL AND expires_at > ?`, secret.HashToken(token), s.now().Unix()).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrResetInvalid
	}
	if err != nil {
		return nil, err
	}
	return s.userByID(ctx, userID)
}

// ResetPassword sets a new password through a reset link, uses the link up
// and logs the user out everywhere. A disabled account stays disabled.
func (s *Service) ResetPassword(ctx context.Context, token, password string) (*User, error) {
	if err := checkPasswordStrength(password); err != nil {
		return nil, err
	}
	hash, err := secret.HashPassword(password)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	now := s.now().Unix()
	var resetID, userID int64
	err = tx.QueryRowContext(ctx, `SELECT id, user_id FROM password_resets
		WHERE token_hash = ? AND used_at IS NULL AND expires_at > ?`, secret.HashToken(token), now).Scan(&resetID, &userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrResetInvalid
	}
	if err != nil {
		return nil, err
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE password_resets SET used_at = ? WHERE id = ?`, []any{now, resetID}},
		{`UPDATE users SET password_hash = ? WHERE id = ?`, []any{hash, userID}},
		{`DELETE FROM sessions WHERE user_id = ?`, []any{userID}},
	} {
		if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.userByID(ctx, userID)
}
