package auth

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/aaronlin0122/hako/internal/secret"
)

// CreatePasswordReset makes a one-time link, valid for a day, that lets a
// user choose a new password. Earlier unused links for the user stop
// working. It returns the token that goes into the link. The admin's own
// account has none: a session alone, perhaps a stolen one, would then set a
// new password without the current one.
func (s *Service) CreatePasswordReset(ctx context.Context, createdBy, userID int64) (string, time.Time, error) {
	u, err := s.userByID(ctx, userID)
	if err != nil {
		return "", time.Time{}, err
	}
	if u.Role == RoleAdmin {
		return "", time.Time{}, ErrCannotChangeAdmin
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
// ErrResetInvalid without saying why it is not usable: used, expired, or
// for an account that is disabled.
func (s *Service) LookupPasswordReset(ctx context.Context, token string) (*User, error) {
	var userID int64
	err := s.db.QueryRowContext(ctx, `SELECT r.user_id FROM password_resets r JOIN users u ON u.id = r.user_id
		WHERE r.token_hash = ? AND r.used_at IS NULL AND r.expires_at > ? AND u.disabled_at IS NULL`,
		secret.HashToken(token), s.now().Unix()).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrResetInvalid
	}
	if err != nil {
		return nil, err
	}
	return s.userByID(ctx, userID)
}

// ResetPassword sets a new password through a reset link, uses the link up
// and logs the user out everywhere. A disabled account's link is not
// usable.
func (s *Service) ResetPassword(ctx context.Context, token, password string) (*User, error) {
	if err := checkPasswordStrength(password); err != nil {
		return nil, err
	}
	// A link that is no good is refused before the costly hash, and again
	// below, once it is about to be used up.
	var live bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM password_resets r JOIN users u ON u.id = r.user_id
		WHERE r.token_hash = ? AND r.used_at IS NULL AND r.expires_at > ? AND u.disabled_at IS NULL)`,
		secret.HashToken(token), s.now().Unix()).Scan(&live); err != nil {
		return nil, err
	}
	if !live {
		return nil, ErrResetInvalid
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
	now := s.now().Unix()
	var resetID, userID int64
	// A disabled account's link changes nothing: the account could not use
	// the password anyway.
	err = tx.QueryRowContext(ctx, `SELECT r.id, r.user_id FROM password_resets r JOIN users u ON u.id = r.user_id
		WHERE r.token_hash = ? AND r.used_at IS NULL AND r.expires_at > ? AND u.disabled_at IS NULL`,
		secret.HashToken(token), now).Scan(&resetID, &userID)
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
		{`DELETE FROM login_challenges WHERE user_id = ?`, []any{userID}},
	} {
		if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	u, err := s.userByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	// The link proved who it is: wrong guesses by others no longer keep
	// the account locked.
	if _, err := s.db.ExecContext(ctx, `DELETE FROM login_failures WHERE key = ?`, accountKey(u.Username)); err != nil {
		return nil, err
	}
	return u, nil
}
