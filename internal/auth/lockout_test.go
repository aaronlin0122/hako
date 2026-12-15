package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

func TestLoginLockout(t *testing.T) {
	s, now := newTestService(t)
	ctx := context.Background()
	if _, err := s.Setup(ctx, "aaron", "Aaron", goodPassword); err != nil {
		t.Fatal(err)
	}
	stranger := Client{IP: "203.0.113.9", Limited: true}

	for i := range freeFailures - 1 {
		_, _, err := login(s, ctx, "aaron", "wrong password!", stranger)
		var wrong *WrongPasswordError
		if !errors.As(err, &wrong) || !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("failure %d: got %v", i+1, err)
		}
		if want := freeFailures - 1 - i; wrong.Remaining != want {
			t.Fatalf("failure %d: %d left, want %d", i+1, wrong.Remaining, want)
		}
	}
	// The fifth wrong password starts a one-minute lock at once.
	_, _, err := login(s, ctx, "aaron", "wrong password!", stranger)
	var locked *LockedError
	if !errors.As(err, &locked) || locked.Until.Sub(*now) != firstLock {
		t.Fatalf("fifth failure: got %v", err)
	}
	// While locked even the right password is refused, from anywhere on the
	// internet: the account name is locked too.
	elsewhere := Client{IP: "198.51.100.7", Limited: true}
	for _, c := range []Client{stranger, elsewhere} {
		if _, _, err := login(s, ctx, "aaron", goodPassword, c); !errors.As(err, new(*LockedError)) {
			t.Fatalf("locked login from %s: got %v", c.IP, err)
		}
	}
	// The home network is never locked.
	if _, _, err := login(s, ctx, "aaron", goodPassword, Client{IP: "192.168.1.5"}); err != nil {
		t.Fatalf("login from home: %v", err)
	}

	// Each further failure doubles the lock.
	*now = now.Add(firstLock + time.Second)
	_, _, err = login(s, ctx, "aaron", "wrong password!", stranger)
	if !errors.As(err, &locked) || locked.Until.Sub(*now) != 2*firstLock {
		t.Fatalf("sixth failure: got %v", err)
	}
	locks, err := s.Locks(ctx)
	if err != nil || len(locks) != 2 {
		t.Fatalf("locks = %+v, %v", locks, err)
	}

	// Lifting the locks lets the right password in, which clears the count.
	for _, l := range locks {
		if err := s.Unlock(ctx, l.Kind, l.Value); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := login(s, ctx, "aaron", goodPassword, stranger); err != nil {
		t.Fatalf("after lifting: %v", err)
	}
	_, _, err = login(s, ctx, "aaron", "wrong password!", stranger)
	if wrong := (*WrongPasswordError)(nil); !errors.As(err, &wrong) || wrong.Remaining != freeFailures-1 {
		t.Fatalf("count not cleared: %v", err)
	}
}

// A stranger who keeps the account locked does not keep out a browser its
// user signed in on: that one is held to its own address's count.
func TestKnownDeviceSignsInWhileLocked(t *testing.T) {
	s, now := newTestService(t)
	ctx := context.Background()
	aaron, err := s.Setup(ctx, "aaron", "Aaron", goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	for i := range freeFailures {
		stranger := Client{IP: fmt.Sprintf("203.0.113.%d", i+1), Limited: true}
		_, _, _ = login(s, ctx, "aaron", "wrong password!", stranger)
	}
	device := func(id int64) string {
		t.Helper()
		token, err := s.DeviceToken(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	if _, err := s.db.Exec(`INSERT INTO users (id, username, display_name, password_hash, role, created_at)
		VALUES (?, 'mika', 'Mika', 'x', 'friend', 0)`, aaron.ID+1); err != nil {
		t.Fatal(err)
	}
	phone := Client{IP: "198.51.100.7", Limited: true}
	if _, _, err := login(s, ctx, "aaron", goodPassword, phone); !errors.As(err, new(*LockedError)) {
		t.Fatalf("an unknown browser while locked: %v", err)
	}
	for _, c := range []struct {
		name   string
		device string
	}{
		{"another account's", device(aaron.ID + 1)},
		{"forged", "device:1:1"},
	} {
		phone.Device = c.device
		if _, _, err := login(s, ctx, "aaron", goodPassword, phone); !errors.As(err, new(*LockedError)) {
			t.Fatalf("%s device token while locked: %v", c.name, err)
		}
	}
	phone.Device = device(aaron.ID)
	if _, _, err := login(s, ctx, "aaron", goodPassword, phone); err != nil {
		t.Fatalf("a known browser while locked: %v", err)
	}
	// Under another password it is a stranger again: a browser that knew
	// the old one is not let past the lock with the new.
	known := Client{IP: "198.51.100.8", Limited: true, Device: device(aaron.ID)}
	var hash string
	if err := s.db.QueryRow(`SELECT password_hash FROM users WHERE id = ?`, aaron.ID).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	setHash := func(h string) {
		t.Helper()
		if _, err := s.db.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, h, aaron.ID); err != nil {
			t.Fatal(err)
		}
	}
	setHash("changed")
	if ok, err := s.knownDevice(ctx, known, "aaron"); ok || err != nil {
		t.Fatalf("a browser known under the old password: %v %v", ok, err)
	}
	if ok, err := s.knownDevice(ctx, Client{Device: device(aaron.ID)}, "aaron"); !ok || err != nil {
		t.Fatalf("a browser known under the password now: %v %v", ok, err)
	}
	setHash(hash)
	// Its own wrong passwords still lock its address.
	for range freeFailures - 1 {
		_, _, _ = login(s, ctx, "aaron", "wrong password!", phone)
	}
	if _, _, err := login(s, ctx, "aaron", "wrong password!", phone); !errors.As(err, new(*LockedError)) {
		t.Fatalf("a known browser guessing: %v", err)
	}
	// And a token goes stale.
	old := Client{IP: "192.0.2.50", Limited: true, Device: device(aaron.ID)}
	*now = now.Add(deviceLife + time.Hour)
	for i := range freeFailures {
		stranger := Client{IP: fmt.Sprintf("203.0.113.%d", 100+i), Limited: true}
		_, _, _ = login(s, ctx, "aaron", "wrong password!", stranger)
	}
	if _, _, err := login(s, ctx, "aaron", goodPassword, old); !errors.As(err, new(*LockedError)) {
		t.Fatalf("a stale device token while locked: %v", err)
	}
}

func TestLockoutCaps(t *testing.T) {
	s, now := newTestService(t)
	ctx := context.Background()
	stranger := Client{IP: "203.0.113.9", Limited: true}
	keys, err := s.lockKeys(ctx, stranger, "nobody")
	if err != nil {
		t.Fatal(err)
	}
	var until time.Time
	for range 20 {
		_, u, err := s.recordFailure(ctx, keys)
		if err != nil {
			t.Fatal(err)
		}
		until = u
	}
	// The latest lock is the address's, which may last an hour; the
	// account's stops at 15 minutes.
	if got := until.Sub(*now); got != maxAddressLock {
		t.Fatalf("lock = %v, want %v", got, maxAddressLock)
	}
	locks, _ := s.Locks(ctx)
	for _, l := range locks {
		want := maxAddressLock
		if l.Kind == "user" {
			want = maxAccountLock
		}
		if l.Until.Sub(*now) != want {
			t.Errorf("%s lock = %v, want %v", l.Kind, l.Until.Sub(*now), want)
		}
	}

	// A day after the last failure, the count starts again.
	*now = now.Add(failureMemory + time.Hour)
	if err := s.ForgetExpired(ctx); err != nil {
		t.Fatal(err)
	}
	if locks, _ := s.Locks(ctx); len(locks) != 0 {
		t.Fatalf("locks after a day: %+v", locks)
	}
	remaining, _, err := s.recordFailure(ctx, keys)
	if err != nil || remaining != freeFailures-1 {
		t.Fatalf("after a day: %d left, %v", remaining, err)
	}
}

func TestDevicesAndPasswordChange(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	if _, err := s.Setup(ctx, "aaron", "Aaron", goodPassword); err != nil {
		t.Fatal(err)
	}
	phone, _, err := login(s, ctx, "aaron", goodPassword, Client{UserAgent: "phone", IP: "100.64.0.2"})
	if err != nil {
		t.Fatal(err)
	}
	laptop, u, err := login(s, ctx, "aaron", goodPassword, Client{UserAgent: "laptop", IP: "192.168.1.5"})
	if err != nil {
		t.Fatal(err)
	}

	devices, err := s.Sessions(ctx, u.ID, laptop)
	if err != nil || len(devices) != 2 {
		t.Fatalf("devices = %+v, %v", devices, err)
	}
	var phoneID int64
	for _, d := range devices {
		if d.Current != (d.UserAgent == "laptop") {
			t.Errorf("device %s current = %v", d.UserAgent, d.Current)
		}
		if d.UserAgent == "phone" {
			phoneID = d.ID
		}
	}

	// Ending the phone's session logs it out; someone else's id is refused.
	if err := s.EndSession(ctx, u.ID+1, phoneID); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("ending another user's session: %v", err)
	}
	if err := s.EndSession(ctx, u.ID, phoneID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, phone); !errors.Is(err, ErrNotAuthenticated) {
		t.Fatalf("phone still logged in: %v", err)
	}

	// Changing the password needs the current one and logs out the others.
	tablet, _, _ := login(s, ctx, "aaron", goodPassword, Client{UserAgent: "tablet"})
	resetLink, _, err := s.CreatePasswordReset(ctx, u.ID, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	const next = "a brand new password"
	if err := s.ChangePassword(ctx, u.ID, "not my password", next, laptop, Client{}); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong current password: %v", err)
	}
	if err := s.ChangePassword(ctx, u.ID, goodPassword, next, laptop, Client{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, tablet); !errors.Is(err, ErrNotAuthenticated) {
		t.Fatalf("tablet still logged in: %v", err)
	}
	if _, err := s.Authenticate(ctx, laptop); err != nil {
		t.Fatalf("this device was logged out: %v", err)
	}
	if _, err := s.LookupPasswordReset(ctx, resetLink); !errors.Is(err, ErrResetInvalid) {
		t.Fatalf("a reset link from before the new password still works: %v", err)
	}
	other, _, err := login(s, ctx, "aaron", next, Client{})
	if err != nil {
		t.Fatalf("new password: %v", err)
	}

	// Logging out every other device keeps only this one.
	if err := s.EndOtherSessions(ctx, u.ID, laptop); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, other); !errors.Is(err, ErrNotAuthenticated) {
		t.Fatalf("other device still logged in: %v", err)
	}
	if devices, _ := s.Sessions(ctx, u.ID, laptop); len(devices) != 1 || !devices[0].Current {
		t.Fatalf("devices after ending the others = %+v", devices)
	}
}

func TestForgetExpiredDropsSessionsPastTheirEnd(t *testing.T) {
	s, now := newTestService(t)
	ctx := context.Background()
	if _, err := s.Setup(ctx, "aaron", "Aaron", goodPassword); err != nil {
		t.Fatal(err)
	}
	if _, _, err := login(s, ctx, "aaron", goodPassword, Client{UserAgent: "left behind"}); err != nil {
		t.Fatal(err)
	}
	count := func() (n int) {
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if err := s.ForgetExpired(ctx); err != nil || count() != 1 {
		t.Fatalf("live session dropped: %d %v", count(), err)
	}
	// The admin lifetime is 7 days; nobody comes back to this one.
	*now = now.Add(8 * 24 * time.Hour)
	if err := s.ForgetExpired(ctx); err != nil || count() != 0 {
		t.Fatalf("expired session kept: %d %v", count(), err)
	}
}

// TestLoginLockoutAtOnce sends a burst of guesses together: each sees the
// failures counted before it, so the lock still comes after freeFailures.
func TestLoginLockoutAtOnce(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	if _, err := s.Setup(ctx, "aaron", "Aaron", goodPassword); err != nil {
		t.Fatal(err)
	}
	stranger := Client{IP: "203.0.113.9", Limited: true}
	const burst = 12
	errs := make(chan error, burst)
	var wg sync.WaitGroup
	for range burst {
		wg.Go(func() {
			_, _, err := login(s, ctx, "aaron", "wrong password!", stranger)
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	wrong := 0
	for err := range errs {
		var w *WrongPasswordError
		var l *LockedError
		switch {
		case errors.As(err, &w):
			wrong++
		case !errors.As(err, &l):
			t.Errorf("unexpected: %v", err)
		}
	}
	var failures int
	if err := s.db.QueryRow(`SELECT failures FROM login_failures WHERE key = 'user:aaron'`).Scan(&failures); err != nil {
		t.Fatal(err)
	}
	if wrong != freeFailures-1 || failures != freeFailures {
		t.Errorf("%d told how many are left, %d counted; want %d and %d", wrong, failures, freeFailures-1, freeFailures)
	}
}

func TestLockKeyWholeCharacters(t *testing.T) {
	// 22 three-byte characters: 66 bytes, so the cut at 64 falls inside one.
	name := strings.Repeat("學", 22)
	s, _ := newTestService(t)
	keys, err := s.lockKeys(context.Background(), Client{IP: "203.0.113.9"}, name)
	if err != nil {
		t.Fatal(err)
	}
	key := keys[1].key
	if !utf8.ValidString(key) || key != "user:"+strings.Repeat("學", 21) {
		t.Fatalf("key = %q", key)
	}
}

func TestHomeGuessesWaitTheirTurn(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	if _, err := s.Setup(ctx, "aaron", "Aaron", goodPassword); err != nil {
		t.Fatal(err)
	}
	s.homePause = 100 * time.Millisecond
	home := Client{IP: "192.168.1.20"}
	start := time.Now()
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if _, err := s.Login(ctx, "aaron", "wrong-password-123", home); !errors.Is(err, ErrInvalidCredentials) {
				t.Errorf("err = %v, want ErrInvalidCredentials", err)
			}
		})
	}
	wg.Wait()
	if took := time.Since(start); took < 3*s.homePause {
		t.Fatalf("3 wrong passwords from home took %v, want one at a time with a pause each", took)
	}
	if _, err := s.Login(ctx, "aaron", goodPassword, home); err != nil {
		t.Fatalf("home locked out: %v", err)
	}
}
