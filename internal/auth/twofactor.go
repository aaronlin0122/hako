package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"database/sql"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/secret"
)

// Two-step verification uses TOTP (RFC 6238) with the usual parameters, which
// every authenticator app understands: SHA-1, 6 digits, 30-second steps. A
// code is accepted one step early or late, for clocks that drift, and only
// once.
const (
	totpStep      = 30
	totpDigits    = 6
	totpSkew      = 1
	recoveryCount = 10
	challengeTTL  = 5 * time.Minute
	// A challenge takes this many wrong codes; then the password is asked
	// for again.
	challengeTries = 5
	// A key being set up takes this many codes; then setup starts again.
	setupTries = 5
)

// Errors of two-step verification.
var (
	ErrTwoFactorAdminOnly = apperr.New(apperr.Forbidden, "two_factor_admin_only")
	ErrTwoFactorOn        = apperr.New(apperr.Conflict, "two_factor_on")
	ErrTwoFactorNotSetUp  = apperr.New(apperr.Conflict, "two_factor_not_set_up")
	ErrTwoFactorOff       = apperr.New(apperr.Conflict, "two_factor_off")
	ErrWrongCode          = apperr.New(apperr.Invalid, "wrong_code")
	ErrChallengeInvalid   = apperr.New(apperr.Gone, "challenge_invalid")
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// LoginResult is a finished login, or one waiting for its second step.
type LoginResult struct {
	// Token and User are set once the user is logged in.
	Token string
	User  *User
	// Challenge is set instead when a verification code is needed; it goes
	// back with the code to LoginWithCode.
	Challenge string
}

// TwoFactorSetup is what the user adds to an authenticator app.
type TwoFactorSetup struct {
	// Key is the base32 secret, for typing in by hand.
	Key string
	// URI is the otpauth:// link, shown as a QR code.
	URI string
}

// TwoFactorStatus says whether a user has two-step verification on.
type TwoFactorStatus struct {
	Enabled bool
	// RecoveryLeft counts unused recovery codes.
	RecoveryLeft int
}

// TwoFactor returns a user's two-step verification status.
func (s *Service) TwoFactor(ctx context.Context, userID int64) (TwoFactorStatus, error) {
	var st TwoFactorStatus
	err := s.db.QueryRowContext(ctx, `SELECT enabled_at IS NOT NULL,
		(SELECT COUNT(*) FROM recovery_codes WHERE user_id = ? AND used_at IS NULL)
		FROM two_factor WHERE user_id = ?`, userID, userID).Scan(&st.Enabled, &st.RecoveryLeft)
	if errors.Is(err, sql.ErrNoRows) {
		return TwoFactorStatus{}, nil
	}
	if !st.Enabled {
		st.RecoveryLeft = 0
	}
	return st, err
}

// BeginTwoFactor makes a new key for the user to add to an authenticator
// app, once the password confirms it is them: a session taken over could
// otherwise tie the account to a stranger's app and lock its owner out.
// Nothing changes at login until EnableTwoFactor confirms a code.
func (s *Service) BeginTwoFactor(ctx context.Context, userID int64, password string, c Client) (*TwoFactorSetup, error) {
	u, err := s.userByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !u.IsAdmin() {
		return nil, ErrTwoFactorAdminOnly
	}
	if err := s.confirmPassword(ctx, userID, password, c); err != nil {
		return nil, err
	}
	if st, err := s.TwoFactor(ctx, userID); err != nil {
		return nil, err
	} else if st.Enabled {
		return nil, ErrTwoFactorOn
	}
	key := make([]byte, 20)
	rand.Read(key)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO two_factor (user_id, sealed_key) VALUES (?, ?)
		ON CONFLICT (user_id) DO UPDATE SET sealed_key = excluded.sealed_key, enabled_at = NULL, last_step = 0,
			setup_tries = 0`,
		userID, s.box.Seal(key)); err != nil {
		return nil, err
	}
	encoded := b32.EncodeToString(key)
	label := url.PathEscape("hako:" + u.Username)
	uri := fmt.Sprintf("otpauth://totp/%s?secret=%s&issuer=hako&algorithm=SHA1&digits=%d&period=%d",
		label, encoded, totpDigits, totpStep)
	return &TwoFactorSetup{Key: encoded, URI: uri}, nil
}

// EnableTwoFactor turns two-step verification on once the user proves the
// app works by sending a code. It returns the recovery codes, shown once.
// Every session but currentToken's ends: one turns it on for fear someone
// else is signed in, and that one must come back through the second step.
func (s *Service) EnableTwoFactor(ctx context.Context, userID int64, code, currentToken string) ([]string, error) {
	// The try is taken before the code is tested, so codes sent at once
	// cannot test more than setupTries between them.
	var sealed []byte
	err := s.db.QueryRowContext(ctx, `UPDATE two_factor SET setup_tries = setup_tries + 1
		WHERE user_id = ? AND enabled_at IS NULL AND setup_tries < ? RETURNING sealed_key`,
		userID, setupTries).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		if st, err := s.TwoFactor(ctx, userID); err != nil {
			return nil, err
		} else if st.Enabled {
			return nil, ErrTwoFactorOn
		}
		// Not set up, or its tries are spent: the key goes, and setup
		// starts again with the password.
		if _, err := s.db.ExecContext(ctx, `DELETE FROM two_factor WHERE user_id = ? AND enabled_at IS NULL`,
			userID); err != nil {
			return nil, err
		}
		return nil, ErrTwoFactorNotSetUp
	}
	if err != nil {
		return nil, err
	}
	key, err := s.box.Open(sealed)
	if err != nil {
		return nil, err
	}
	step, ok := matchCode(key, code, s.now(), 0)
	if !ok {
		return nil, ErrWrongCode
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// Only the key the code was checked against, and only once: a new setup
	// since, or the same code sent twice, turns nothing on.
	res, err := tx.ExecContext(ctx, `UPDATE two_factor SET enabled_at = ?, last_step = ?, setup_tries = 0
		WHERE user_id = ? AND enabled_at IS NULL AND sealed_key = ?`, s.now().Unix(), step, userID, sealed)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return nil, err
	} else if n == 0 {
		return nil, ErrTwoFactorNotSetUp
	}
	codes, err := replaceRecoveryCodes(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash != ?`,
		userID, secret.HashToken(currentToken)); err != nil {
		return nil, err
	}
	return codes, tx.Commit()
}

// DisableTwoFactor turns two-step verification off after checking the
// user's password and a code.
func (s *Service) DisableTwoFactor(ctx context.Context, userID int64, password, code string, c Client) error {
	if err := s.confirmIdentity(ctx, userID, password, code, c); err != nil {
		return err
	}
	return s.removeTwoFactor(ctx, userID)
}

// RemoveTwoFactor turns two-step verification off without a password, for
// the owner at the server itself (hako two-factor off).
func (s *Service) RemoveTwoFactor(ctx context.Context, username string) error {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT u.id FROM users u JOIN two_factor t ON t.user_id = u.id
		WHERE u.username = ?`, strings.ToLower(username)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrTwoFactorOff
	}
	if err != nil {
		return err
	}
	return s.removeTwoFactor(ctx, id)
}

func (s *Service) removeTwoFactor(ctx context.Context, userID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{`DELETE FROM two_factor WHERE user_id = ?`,
		`DELETE FROM recovery_codes WHERE user_id = ?`, `DELETE FROM login_challenges WHERE user_id = ?`} {
		if _, err := tx.ExecContext(ctx, q, userID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// NewRecoveryCodes replaces a user's recovery codes after checking the
// password and a code.
func (s *Service) NewRecoveryCodes(ctx context.Context, userID int64, password, code string, c Client) ([]string, error) {
	if err := s.confirmIdentity(ctx, userID, password, code, c); err != nil {
		return nil, err
	}
	if st, err := s.TwoFactor(ctx, userID); err != nil {
		return nil, err
	} else if !st.Enabled {
		return nil, ErrTwoFactorOff
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	codes, err := replaceRecoveryCodes(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	return codes, tx.Commit()
}

// recoveryAlphabet leaves out letters and digits that look alike.
const recoveryAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

func replaceRecoveryCodes(ctx context.Context, tx *sql.Tx, userID int64) ([]string, error) {
	if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ?`, userID); err != nil {
		return nil, err
	}
	codes := make([]string, recoveryCount)
	for i := range codes {
		raw := make([]byte, 10)
		for j := range raw {
			raw[j] = recoveryAlphabet[randIntn(len(recoveryAlphabet))]
		}
		codes[i] = string(raw[:5]) + "-" + string(raw[5:])
		if _, err := tx.ExecContext(ctx, `INSERT INTO recovery_codes (user_id, code_hash) VALUES (?, ?)`,
			userID, recoveryHash(codes[i])); err != nil {
			return nil, err
		}
	}
	return codes, nil
}

func randIntn(n int) int {
	var b [1]byte
	for {
		rand.Read(b[:])
		// Reject the top of the range so every letter is equally likely.
		if int(b[0]) < 256-256%n {
			return int(b[0]) % n
		}
	}
}

// recoveryHash hashes a recovery code as typed, ignoring case, spaces and
// dashes. The codes are random enough that SHA-256 is enough.
func recoveryHash(code string) []byte {
	code = strings.ToLower(strings.NewReplacer("-", "", " ", "").Replace(code))
	h := sha256.Sum256([]byte(code))
	return h[:]
}

// startChallenge records that userID got the password right and now needs
// a code. It returns the token the browser sends back with the code.
func (s *Service) startChallenge(ctx context.Context, userID int64) (string, error) {
	token, hash, err := secret.NewToken()
	if err != nil {
		return "", err
	}
	now := s.now()
	if _, err := s.db.ExecContext(ctx, `DELETE FROM login_challenges WHERE expires_at <= ?`, now.Unix()); err != nil {
		return "", err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO login_challenges (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		hash, userID, now.Add(challengeTTL).Unix())
	return token, err
}

// LoginWithCode finishes a login that needed a code: one from the
// authenticator app, or an unused recovery code. Wrong codes count toward
// the login lockout from the internet, like wrong passwords. Once the
// challenge is known, a failure still returns its user, for the log.
func (s *Service) LoginWithCode(ctx context.Context, challenge, code string, c Client) (string, *User, error) {
	hash := secret.HashToken(challenge)
	var (
		userID   int64
		password string
	)
	// The try is taken before the code is tested, so codes sent at once
	// cannot test more than challengeTries between them. The password the
	// challenge stands for is read with it: a change of password since
	// voids the session this would start.
	err := s.db.QueryRowContext(ctx, `UPDATE login_challenges SET attempts = attempts + 1
		WHERE token_hash = ? AND expires_at > ? AND attempts < ?
		RETURNING user_id, (SELECT password_hash FROM users WHERE users.id = login_challenges.user_id)`,
		hash, s.now().Unix(), challengeTries).Scan(&userID, &password)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrChallengeInvalid
	}
	if err != nil {
		return "", nil, err
	}
	u, err := s.userByID(ctx, userID)
	if err != nil {
		return "", nil, err
	}
	keys, err := s.lockKeys(ctx, c, u.Username)
	if err != nil {
		return "", u, err
	}
	done, err := s.checkLock(ctx, keys, c)
	if err != nil {
		return "", u, err
	}
	defer done()
	ok, err := s.useCode(ctx, userID, code)
	if err != nil {
		return "", nil, err
	}
	if !ok {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM login_challenges WHERE token_hash = ? AND attempts >= ?`,
			hash, challengeTries); err != nil {
			return "", nil, err
		}
		if err := s.countFailure(ctx, keys, c); err != nil {
			return "", u, err
		}
		return "", u, ErrWrongCode
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM login_challenges WHERE token_hash = ?`, hash); err != nil {
		return "", nil, err
	}
	if c.Limited {
		if err := s.clearFailures(ctx, keys); err != nil {
			return "", nil, err
		}
	}
	token, err := s.startSession(ctx, userID, c, nil, "password_hash = ?", password)
	if err != nil {
		return "", nil, err
	}
	u, err = s.userByID(ctx, userID)
	return token, u, err
}

// confirmIdentity checks a logged-in user's password before a change that
// could take the second step away: with two-step verification on, a code
// too, so someone at an open session who learnt the password cannot turn
// it off, nor make recovery codes or a passkey that skip it. A wrong code
// counts toward the lockout as a wrong password does.
func (s *Service) confirmIdentity(ctx context.Context, userID int64, password, code string, c Client) error {
	if err := s.confirmPassword(ctx, userID, password, c); err != nil {
		return err
	}
	st, err := s.TwoFactor(ctx, userID)
	if err != nil || !st.Enabled {
		return err
	}
	u, err := s.userByID(ctx, userID)
	if err != nil {
		return err
	}
	keys, err := s.lockKeys(ctx, c, u.Username)
	if err != nil {
		return err
	}
	done, err := s.checkLock(ctx, keys, c)
	if err != nil {
		return err
	}
	defer done()
	ok, err := s.useCode(ctx, userID, code)
	if err != nil || ok {
		return err
	}
	if err := s.countFailure(ctx, keys, c); err != nil {
		return err
	}
	return ErrWrongCode
}

// useCode accepts a TOTP code it has not accepted before, or uses up a
// recovery code.
func (s *Service) useCode(ctx context.Context, userID int64, code string) (bool, error) {
	var (
		sealed   []byte
		lastStep int64
	)
	err := s.db.QueryRowContext(ctx, `SELECT sealed_key, last_step FROM two_factor
		WHERE user_id = ? AND enabled_at IS NOT NULL`, userID).Scan(&sealed, &lastStep)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	key, err := s.box.Open(sealed)
	if err != nil {
		return false, err
	}
	if step, ok := matchCode(key, code, s.now(), lastStep); ok {
		// The step check in the WHERE makes two requests with the same
		// code race safely: only one updates the row.
		res, err := s.db.ExecContext(ctx, `UPDATE two_factor SET last_step = ? WHERE user_id = ? AND last_step < ?`,
			step, userID, step)
		if err != nil {
			return false, err
		}
		n, err := res.RowsAffected()
		return n == 1, err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE recovery_codes SET used_at = ?
		WHERE user_id = ? AND code_hash = ? AND used_at IS NULL`, s.now().Unix(), userID, recoveryHash(code))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// matchCode reports whether code is the TOTP code for a step near now that
// is later than after, and which step it was.
func matchCode(key []byte, code string, now time.Time, after int64) (int64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != totpDigits {
		return 0, false
	}
	current := now.Unix() / totpStep
	for step := current - totpSkew; step <= current+totpSkew; step++ {
		if step > after && hmac.Equal([]byte(totpCode(key, step)), []byte(code)) {
			return step, true
		}
	}
	return 0, false
}

// totpCode is the code for one 30-second step.
func totpCode(key []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	n := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", totpDigits, n%1_000_000)
}
