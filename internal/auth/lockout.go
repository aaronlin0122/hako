package auth

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/netpolicy"
)

// Login lockout. Only logins from the internet count and are locked: this
// computer, the home network and Tailscale belong to the owner, who must not
// be locked out of their own server by a stranger guessing passwords.
const (
	// freeFailures wrong passwords in a row are allowed before the first lock.
	freeFailures = 5
	// The first lock lasts firstLock; each further failure doubles it.
	firstLock = time.Minute
	// An address can be locked for long; an account only briefly, so a
	// stranger cannot keep a friend out for long by typing their name.
	maxAddressLock = time.Hour
	maxAccountLock = 15 * time.Minute
	// Failures are forgotten a day after the last one.
	failureMemory = 24 * time.Hour
)

// Client describes who is asking: where from and with which browser.
type Client struct {
	IP        string
	UserAgent string
	// Limited is true for requests from the internet: their failed logins
	// count towards a lock.
	Limited bool
	// Device is the DeviceToken the browser carries, if any.
	Device string
}

// LockedError means logins are refused until Until, even with the right
// password.
type LockedError struct{ Until time.Time }

var errLocked = apperr.New(apperr.TooMany, "login_locked")

func (e *LockedError) Error() string { return e.AppError().Error() }

// AppError gives the code to send, with the minutes left of the lock.
func (e *LockedError) AppError() *apperr.Error {
	return errLocked.With("minutes", e.Minutes(time.Now()))
}

// Minutes is how long is left of the lock at now, rounded up.
func (e *LockedError) Minutes(now time.Time) int {
	return max(1, int(math.Ceil(e.Until.Sub(now).Minutes())))
}

// WrongPasswordError is ErrInvalidCredentials with the number of wrong
// passwords left before a lock.
type WrongPasswordError struct{ Remaining int }

var errNearLock = apperr.New(apperr.Unauthenticated, "invalid_credentials_near_lock")

func (e *WrongPasswordError) Error() string { return e.AppError().Error() }

// AppError warns when few wrong passwords are left before a lock.
func (e *WrongPasswordError) AppError() *apperr.Error {
	if e.Remaining > 2 {
		return ErrInvalidCredentials
	}
	return errNearLock.With("remaining", e.Remaining)
}

func (e *WrongPasswordError) Unwrap() error { return ErrInvalidCredentials }

type lockKey struct {
	key string
	max time.Duration
}

// lockKeys are what a login as username from c is counted by: its address,
// and the account, unless c is a browser the account was signed in on.
// Wrong passwords from such a browser count against its address alone, so
// a stranger who keeps the account locked does not keep its user out.
func (s *Service) lockKeys(ctx context.Context, c Client, username string) ([]lockKey, error) {
	keys := []lockKey{{"ip:" + netpolicy.AddressKey(c.IP), maxAddressLock}}
	known, err := s.knownDevice(ctx, c, username)
	if err != nil || known {
		return keys, err
	}
	return append(keys, lockKey{accountKey(username), maxAccountLock}), nil
}

// accountKey is the key of the failures counted against an account.
func accountKey(username string) string {
	if len(username) > 64 {
		// Cut at a character's start: half a character would not survive
		// JSON, and the lock could then not be lifted by its listed name.
		n := 64
		for n > 0 && !utf8.RuneStart(username[n]) {
			n--
		}
		username = username[:n]
	}
	return "user:" + username
}

// lockedUntil returns when the latest lock among keys ends, or the zero time
// when none is in force.
func (s *Service) lockedUntil(ctx context.Context, keys []lockKey) (time.Time, error) {
	var until time.Time
	now := s.now().Unix()
	for _, k := range keys {
		var t int64
		err := s.db.QueryRowContext(ctx, `SELECT locked_until FROM login_failures WHERE key = ?`, k.key).Scan(&t)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return time.Time{}, err
		}
		if t > now && time.Unix(t, 0).After(until) {
			until = time.Unix(t, 0)
		}
	}
	return until, nil
}

// recordFailure counts one more wrong password for each key. It returns how
// many are left before a lock, and the end of any lock it started.
func (s *Service) recordFailure(ctx context.Context, keys []lockKey) (int, time.Time, error) {
	now := s.now()
	remaining := freeFailures
	var until time.Time
	for _, k := range keys {
		var failures, last int64
		err := s.db.QueryRowContext(ctx, `SELECT failures, last_failure_at FROM login_failures WHERE key = ?`,
			k.key).Scan(&failures, &last)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, time.Time{}, err
		}
		if now.Sub(time.Unix(last, 0)) > failureMemory {
			failures = 0
		}
		failures++
		var locked int64
		if failures >= freeFailures {
			lock := min(firstLock<<min(failures-freeFailures, 16), k.max)
			t := now.Add(lock)
			locked = t.Unix()
			if t.After(until) {
				until = t
			}
		}
		remaining = min(remaining, max(0, freeFailures-int(failures)))
		if _, err := s.db.ExecContext(ctx, `INSERT INTO login_failures (key, failures, last_failure_at, locked_until)
			VALUES (?, ?, ?, ?) ON CONFLICT (key) DO UPDATE SET failures = excluded.failures,
			last_failure_at = excluded.last_failure_at, locked_until = excluded.locked_until`,
			k.key, failures, now.Unix(), locked); err != nil {
			return 0, time.Time{}, err
		}
	}
	return remaining, time.Unix(until.Unix(), 0), nil
}

func (s *Service) clearFailures(ctx context.Context, keys []lockKey) error {
	for _, k := range keys {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM login_failures WHERE key = ?`, k.key); err != nil {
			return err
		}
	}
	return nil
}

// ForgetExpired drops failures that no longer count, locks that have ended
// and sessions past their end: one is otherwise dropped only if its browser
// comes back.
func (s *Service) ForgetExpired(ctx context.Context) error {
	now := s.now()
	if _, err := s.db.ExecContext(ctx, `DELETE FROM login_failures WHERE last_failure_at < ? AND locked_until < ?`,
		now.Add(-failureMemory).Unix(), now.Unix()); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now.Unix())
	return err
}

// Lock is an address or account name that may not log in right now.
type Lock struct {
	// Kind is "ip" or "user".
	Kind  string
	Value string
	Until time.Time
}

// Locks lists the locks in force.
func (s *Service) Locks(ctx context.Context) ([]Lock, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, locked_until FROM login_failures
		WHERE locked_until > ? ORDER BY locked_until DESC`, s.now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Lock{}
	for rows.Next() {
		var (
			key   string
			until int64
		)
		if err := rows.Scan(&key, &until); err != nil {
			return nil, err
		}
		kind, value, _ := strings.Cut(key, ":")
		out = append(out, Lock{Kind: kind, Value: value, Until: time.Unix(until, 0)})
	}
	return out, rows.Err()
}

// Unlock lifts a lock and forgets the failures behind it.
func (s *Service) Unlock(ctx context.Context, kind, value string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM login_failures WHERE key = ?`, kind+":"+value)
	return err
}

// checkLock returns a LockedError while keys are locked, for requests from
// the internet. Otherwise the check that follows has the keys to itself
// until it calls done, after counting any failure; from home too, so a
// device there guesses one at a time.
func (s *Service) checkLock(ctx context.Context, keys []lockKey, c Client) (done func(), err error) {
	done, err = s.attempts.lock(ctx, keys)
	if err != nil || !c.Limited {
		return done, err
	}
	until, err := s.lockedUntil(ctx, keys)
	if err == nil && !until.IsZero() {
		err = &LockedError{Until: until}
	}
	if err != nil {
		done()
		return nil, err
	}
	return done, nil
}

// countFailure records a failure for requests from the internet, returning
// a LockedError when it locks keys. From home it only pauses.
func (s *Service) countFailure(ctx context.Context, keys []lockKey, c Client) error {
	if !c.Limited {
		s.pauseAtHome(ctx)
		return nil
	}
	_, until, err := s.recordFailure(ctx, keys)
	if err != nil {
		return err
	}
	if !until.IsZero() {
		return &LockedError{Until: until}
	}
	return nil
}

// pauseAtHome waits homePause, or until ctx ends, while the caller still
// holds its keys' turn.
func (s *Service) pauseAtHome(ctx context.Context) {
	t := time.NewTimer(s.homePause)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}
