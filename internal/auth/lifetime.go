package auth

import (
	"context"
	"strconv"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
)

// Lifetimes are how long a session lasts without use, per role. Each day a
// session is used pushes its end out again by the same amount.
type Lifetimes struct {
	FriendDays int
	AdminDays  int
}

// The defaults and the ranges the admin may choose from.
const (
	defaultFriendDays = 30
	defaultAdminDays  = 7
	MaxFriendDays     = 365
	MaxAdminDays      = 90
)

const (
	friendDaysKey = "session_days_friend"
	adminDaysKey  = "session_days_admin"
)

// ErrInvalidLifetime is returned for a lifetime out of range.
var ErrInvalidLifetime = apperr.New(apperr.Invalid, "invalid_lifetime")

// Lifetimes returns the session lifetimes in force.
func (s *Service) Lifetimes(ctx context.Context) (Lifetimes, error) {
	l := Lifetimes{FriendDays: defaultFriendDays, AdminDays: defaultAdminDays}
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM settings WHERE key IN (?, ?)`, friendDaysKey, adminDaysKey)
	if err != nil {
		return l, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return l, err
		}
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 {
			continue
		}
		if key == friendDaysKey {
			l.FriendDays = n
		} else {
			l.AdminDays = n
		}
	}
	return l, rows.Err()
}

// SetLifetimes changes the session lifetimes. Sessions already open are cut
// short to the new lifetime, counted from their last use, so a shorter
// lifetime takes effect at once.
func (s *Service) SetLifetimes(ctx context.Context, l Lifetimes) error {
	if l.FriendDays < 1 || l.FriendDays > MaxFriendDays || l.AdminDays < 1 || l.AdminDays > MaxAdminDays {
		return ErrInvalidLifetime
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for key, days := range map[string]int{friendDaysKey: l.FriendDays, adminDaysKey: l.AdminDays} {
		if _, err := tx.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, strconv.Itoa(days)); err != nil {
			return err
		}
	}
	for role, days := range map[string]int{RoleFriend: l.FriendDays, RoleAdmin: l.AdminDays} {
		if _, err := tx.ExecContext(ctx, `UPDATE sessions SET expires_at = MIN(expires_at, last_seen_at + ?)
			WHERE user_id IN (SELECT id FROM users WHERE role = ?)`, days*86400, role); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// sessionTTL is how long a session of a user with role lasts from now.
func (s *Service) sessionTTL(ctx context.Context, role string) (time.Duration, error) {
	l, err := s.Lifetimes(ctx)
	if err != nil {
		return 0, err
	}
	days := l.FriendDays
	if role == RoleAdmin {
		days = l.AdminDays
	}
	return time.Duration(days) * 24 * time.Hour, nil
}
