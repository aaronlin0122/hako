package auth

import (
	"context"
	"errors"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// RFC 6238 appendix B, SHA-1 key, last 6 digits.
func TestTOTPVectors(t *testing.T) {
	key := []byte("12345678901234567890")
	for _, c := range []struct {
		unix int64
		want string
	}{{59, "287082"}, {1111111109, "081804"}, {1234567890, "005924"}, {2000000000, "279037"}} {
		if got := totpCode(key, c.unix/totpStep); got != c.want {
			t.Errorf("at %d: %s, want %s", c.unix, got, c.want)
		}
	}
}

func TestTwoFactor(t *testing.T) {
	s, now := newTestService(t)
	ctx := context.Background()
	admin, err := s.Setup(ctx, "aaron", "Aaron", goodPassword)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.BeginTwoFactor(ctx, admin.ID, "not my password", Client{}); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("setup without the password: %v", err)
	}
	setup, err := s.BeginTwoFactor(ctx, admin.ID, goodPassword, Client{})
	if err != nil {
		t.Fatal(err)
	}
	if u, _ := url.Parse(setup.URI); u.Scheme != "otpauth" || u.Query().Get("secret") != setup.Key {
		t.Fatalf("uri %q", setup.URI)
	}
	key, _ := b32.DecodeString(setup.Key)
	code := func() string { return totpCode(key, now.Unix()/totpStep) }

	// Not on until a code is confirmed.
	other, _, err := login(s, ctx, "aaron", goodPassword, Client{})
	if err != nil {
		t.Fatalf("login before confirming: %v", err)
	}
	here, _, _ := login(s, ctx, "aaron", goodPassword, Client{})
	if _, err := s.EnableTwoFactor(ctx, admin.ID, "000000", here); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("wrong confirm code: %v", err)
	}
	recovery, err := s.EnableTwoFactor(ctx, admin.ID, code(), here)
	if err != nil || len(recovery) != recoveryCount {
		t.Fatalf("enable: %v, %d codes", err, len(recovery))
	}
	// Signed in elsewhere before, without the second step: out now.
	if _, err := s.Authenticate(ctx, other); err == nil {
		t.Error("another session outlived turning two-step on")
	}
	if _, err := s.Authenticate(ctx, here); err != nil {
		t.Errorf("the session that turned it on: %v", err)
	}
	if _, err := s.BeginTwoFactor(ctx, admin.ID, goodPassword, Client{}); !errors.Is(err, ErrTwoFactorOn) {
		t.Fatalf("begin again: %v", err)
	}

	// The password alone gives a challenge, not a session.
	res, err := s.Login(ctx, "aaron", goodPassword, Client{})
	if err != nil || res.Challenge == "" || res.Token != "" {
		t.Fatalf("login = %+v, %v", res, err)
	}
	// The code used to confirm does not work again in the same step.
	if _, _, err := s.LoginWithCode(ctx, res.Challenge, code(), Client{}); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("replayed code: %v", err)
	}
	*now = now.Add(totpStep * time.Second)
	token, u, err := s.LoginWithCode(ctx, res.Challenge, code(), Client{})
	if err != nil || u.ID != admin.ID {
		t.Fatalf("code login: %v", err)
	}
	if _, err := s.Authenticate(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.LoginWithCode(ctx, res.Challenge, code(), Client{}); !errors.Is(err, ErrChallengeInvalid) {
		t.Fatalf("challenge reused: %v", err)
	}

	// A recovery code works once, typed loosely.
	res, _ = s.Login(ctx, "aaron", goodPassword, Client{})
	loose := " " + recovery[0][:3] + recovery[0][3:5] + recovery[0][6:] + " "
	if _, _, err := s.LoginWithCode(ctx, res.Challenge, loose, Client{}); err != nil {
		t.Fatalf("recovery code: %v", err)
	}
	res, _ = s.Login(ctx, "aaron", goodPassword, Client{})
	if _, _, err := s.LoginWithCode(ctx, res.Challenge, recovery[0], Client{}); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("used recovery code: %v", err)
	}
	if st, _ := s.TwoFactor(ctx, admin.ID); !st.Enabled || st.RecoveryLeft != recoveryCount-1 {
		t.Fatalf("status %+v", st)
	}

	// A challenge takes five wrong codes, then the password is needed again.
	for range challengeTries - 1 {
		if _, _, err := s.LoginWithCode(ctx, res.Challenge, "111111", Client{}); !errors.Is(err, ErrWrongCode) {
			t.Fatal(err)
		}
	}
	if _, _, err := s.LoginWithCode(ctx, res.Challenge, code(), Client{}); !errors.Is(err, ErrChallengeInvalid) {
		t.Fatalf("worn-out challenge: %v", err)
	}

	// Codes sent at once test no more than the challenge allows.
	res, _ = s.Login(ctx, "aaron", goodPassword, Client{})
	var tested atomic.Int32
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() {
			if _, _, err := s.LoginWithCode(ctx, res.Challenge, "111111", Client{}); errors.Is(err, ErrWrongCode) {
				tested.Add(1)
			}
		})
	}
	wg.Wait()
	if n := tested.Load(); n > challengeTries {
		t.Fatalf("%d codes tested on one challenge", n)
	}

	// From the internet, wrong codes count toward the lockout, and a right
	// password does not reset the count.
	stranger := Client{IP: "203.0.113.9", Limited: true}
	var locked bool
	for range 3 {
		res, err := s.Login(ctx, "aaron", goodPassword, stranger)
		if err != nil {
			locked = errors.As(err, new(*LockedError))
			break
		}
		for range 2 {
			if _, _, err := s.LoginWithCode(ctx, res.Challenge, "111111", stranger); errors.As(err, new(*LockedError)) {
				locked = true
			}
		}
	}
	if !locked {
		t.Fatal("wrong codes from the internet never locked")
	}

	// New recovery codes and turning it off need the password, and a code:
	// the password alone, at an open session, must not take the second step
	// away.
	if _, err := s.NewRecoveryCodes(ctx, admin.ID, "wrong password!!", recovery[8], Client{}); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("recovery codes, wrong password: %v", err)
	}
	if _, err := s.NewRecoveryCodes(ctx, admin.ID, goodPassword, "", Client{}); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("recovery codes, no code: %v", err)
	}
	fresh, err := s.NewRecoveryCodes(ctx, admin.ID, goodPassword, recovery[8], Client{})
	if err != nil || fresh[0] == recovery[0] {
		t.Fatalf("new recovery codes: %v", err)
	}
	if err := s.DisableTwoFactor(ctx, admin.ID, "wrong password!!", fresh[0], Client{}); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("disable, wrong password: %v", err)
	}
	if err := s.DisableTwoFactor(ctx, admin.ID, goodPassword, recovery[9], Client{}); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("disable, an old recovery code: %v", err)
	}
	if err := s.DisableTwoFactor(ctx, admin.ID, goodPassword, fresh[0], Client{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := login(s, ctx, "aaron", goodPassword, Client{}); err != nil {
		t.Fatalf("login after disabling: %v", err)
	}
}

func TestTwoFactorAdminOnlyAndRemove(t *testing.T) {
	s, now := newTestService(t)
	ctx := context.Background()
	admin, _ := s.Setup(ctx, "aaron", "Aaron", goodPassword)
	token, _, _ := s.CreateInvite(ctx, admin.ID, "", Permissions{})
	friend, err := s.AcceptInvite(ctx, token, "mei", "Mei", goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.BeginTwoFactor(ctx, friend.ID, goodPassword, Client{}); !errors.Is(err, ErrTwoFactorAdminOnly) {
		t.Fatalf("friend: %v", err)
	}

	setup, _ := s.BeginTwoFactor(ctx, admin.ID, goodPassword, Client{})
	key, _ := b32.DecodeString(setup.Key)
	if _, err := s.EnableTwoFactor(ctx, admin.ID, totpCode(key, now.Unix()/totpStep), ""); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveTwoFactor(ctx, "mei"); !errors.Is(err, ErrTwoFactorOff) {
		t.Fatalf("remove for an account without it: %v", err)
	}
	if err := s.RemoveTwoFactor(ctx, "AARON"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := login(s, ctx, "aaron", goodPassword, Client{}); err != nil {
		t.Fatalf("login after removing: %v", err)
	}
}

// A key being set up takes a few wrong codes, then is dropped: a session
// taken over cannot guess it. A second enable with the same code turns
// nothing on again.
func TestTwoFactorSetupTries(t *testing.T) {
	s, now := newTestService(t)
	ctx := context.Background()
	admin, _ := s.Setup(ctx, "aaron", "Aaron", goodPassword)
	setup, _ := s.BeginTwoFactor(ctx, admin.ID, goodPassword, Client{})
	key, _ := b32.DecodeString(setup.Key)
	for i := range setupTries {
		if _, err := s.EnableTwoFactor(ctx, admin.ID, "000000", ""); !errors.Is(err, ErrWrongCode) {
			t.Fatalf("wrong code %d: %v", i, err)
		}
	}
	if _, err := s.EnableTwoFactor(ctx, admin.ID, totpCode(key, now.Unix()/totpStep), ""); !errors.Is(err, ErrTwoFactorNotSetUp) {
		t.Fatalf("right code after the tries: %v", err)
	}
	if st, _ := s.TwoFactor(ctx, admin.ID); st.Enabled {
		t.Fatal("turned on")
	}

	// Set up again, the tries start afresh.
	setup, _ = s.BeginTwoFactor(ctx, admin.ID, goodPassword, Client{})
	key, _ = b32.DecodeString(setup.Key)
	if _, err := s.EnableTwoFactor(ctx, admin.ID, "000000", ""); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("wrong code: %v", err)
	}
	code := totpCode(key, now.Unix()/totpStep)
	if _, err := s.EnableTwoFactor(ctx, admin.ID, code, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.EnableTwoFactor(ctx, admin.ID, code, ""); !errors.Is(err, ErrTwoFactorOn) {
		t.Fatalf("enabled twice: %v", err)
	}
}
