package auth

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/secret"
)

// Session is one device a user is logged in on.
type Session struct {
	ID         int64
	UserAgent  string
	IP         string
	CreatedAt  time.Time
	LastSeenAt time.Time
	// Current is the session the request itself uses.
	Current bool
}

// ErrSessionNotFound means the session does not exist or is someone else's.
var ErrSessionNotFound = apperr.New(apperr.NotFound, "session_not_found")

// ErrWrongPassword means the current password given to change it is wrong.
var ErrWrongPassword = apperr.New(apperr.Invalid, "wrong_current_password")

// Sessions lists the devices a user is logged in on: the one the request
// comes from (currentToken) first, then the most recently used.
func (s *Service) Sessions(ctx context.Context, userID int64, currentToken string) ([]Session, error) {
	current := secret.HashToken(currentToken)
	rows, err := s.db.QueryContext(ctx, `SELECT id, token_hash, user_agent, ip, created_at, last_seen_at
		FROM sessions WHERE user_id = ? AND expires_at > ?
		ORDER BY token_hash = ? DESC, last_seen_at DESC, id DESC`,
		userID, s.now().Unix(), current)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		var (
			ses           Session
			hash          []byte
			created, seen int64
		)
		if err := rows.Scan(&ses.ID, &hash, &ses.UserAgent, &ses.IP, &created, &seen); err != nil {
			return nil, err
		}
		ses.CreatedAt, ses.LastSeenAt = time.Unix(created, 0), time.Unix(seen, 0)
		ses.Current = bytes.Equal(hash, current)
		out = append(out, ses)
	}
	return out, rows.Err()
}

// EndSession logs one of a user's devices out.
func (s *Service) EndSession(ctx context.Context, userID, sessionID int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ? AND user_id = ?`, sessionID, userID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrSessionNotFound)
	}
	return nil
}

// EndOtherSessions logs out every device of a user but the one the request
// comes from (currentToken).
func (s *Service) EndOtherSessions(ctx context.Context, userID int64, currentToken string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash != ?`,
		userID, secret.HashToken(currentToken))
	return err
}

// ChangePassword sets a new password after checking the current one, and
// logs out every other device. With removePasskeys it also removes every
// passkey of the account, which a new password does not stop, and so the
// devices signed in with one; this device stays signed in. From the
// internet a wrong current password counts towards the account's login
// lock, so a stolen session cannot be used to guess the password.
func (s *Service) ChangePassword(ctx context.Context, userID int64, current, next string, removePasskeys bool,
	currentToken string, c Client) error {
	if err := s.confirmPassword(ctx, userID, current, c); err != nil {
		return err
	}
	if err := checkPasswordStrength(next); err != nil {
		return err
	}
	hash, err := secret.HashPassword(ctx, next)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash != ?`,
		userID, secret.HashToken(currentToken)); err != nil {
		return err
	}
	if removePasskeys {
		if _, err := tx.ExecContext(ctx, `UPDATE sessions SET passkey_id = NULL WHERE token_hash = ?`,
			secret.HashToken(currentToken)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM passkeys WHERE user_id = ?`, userID); err != nil {
			return err
		}
	}
	if err := s.voidPasswordSteps(ctx, tx, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// voidPasswordSteps ends what stands in for the password or follows it: open
// reset links and logins waiting for a code. After a new password or a
// disabled account, an old link or a password typed earlier must not open it.
func (s *Service) voidPasswordSteps(ctx context.Context, tx *sql.Tx, userID int64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE password_resets SET used_at = ? WHERE user_id = ? AND used_at IS NULL`,
		s.now().Unix(), userID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM login_challenges WHERE user_id = ?`, userID)
	return err
}

// confirmPassword checks a logged-in user's password before a sensitive
// change. From the internet, a wrong one counts toward the login lockout.
func (s *Service) confirmPassword(ctx context.Context, userID int64, password string, c Client) error {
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
	if _, _, err := s.checkPassword(ctx, u.Username, password); err != nil {
		if !errors.Is(err, ErrInvalidCredentials) {
			return err
		}
		if err := s.countFailure(ctx, keys, c); err != nil {
			return err
		}
		return ErrWrongPassword
	}
	return nil
}

// SetBlurR18 sets whether the user's R18 covers are blurred.
func (s *Service) SetBlurR18(ctx context.Context, userID int64, blur bool) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET blur_r18 = ? WHERE id = ?`, blur, userID)
	return err
}

// SetDisplayName changes the name others see for the user.
func (s *Service) SetDisplayName(ctx context.Context, userID int64, name string) (string, error) {
	name, err := normalizeDisplayName(name)
	if err != nil {
		return "", err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE users SET display_name = ? WHERE id = ?`, name, userID)
	return name, err
}
