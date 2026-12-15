package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/descope/virtualwebauthn"
)

// A software authenticator adds a passkey and signs in with it, the way a
// browser would.
func TestPasskeyAddAndLogin(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	admin, err := s.Setup(ctx, "aaron", "Aaron", goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	site := Site{RPID: "localhost", Origin: "http://localhost:8080"}
	rp := virtualwebauthn.RelyingParty{ID: site.RPID, Name: "hako", Origin: site.Origin}

	// A session alone does not add one: the password says it is the user.
	if _, _, err := s.BeginPasskey(ctx, admin.ID, "not-the-password", "", Client{}, site); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong password: got %v", err)
	}
	options, token, err := s.BeginPasskey(ctx, admin.ID, goodPassword, "", Client{}, site)
	if err != nil {
		t.Fatal(err)
	}
	attOpts, err := virtualwebauthn.ParseAttestationOptions(string(options))
	if err != nil {
		t.Fatal(err)
	}
	device := virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: []byte(attOpts.UserID)})
	cred := virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
	created := virtualwebauthn.CreateAttestationResponse(rp, device, cred, *attOpts)

	if _, err := s.FinishPasskey(ctx, admin.ID, token, "", []byte(created)); !errors.Is(err, ErrPasskeyName) {
		t.Fatalf("empty name: got %v", err)
	}
	// A failed finish used up the ceremony; start again.
	options, token, _ = s.BeginPasskey(ctx, admin.ID, goodPassword, "", Client{}, site)
	attOpts, _ = virtualwebauthn.ParseAttestationOptions(string(options))
	created = virtualwebauthn.CreateAttestationResponse(rp, device, cred, *attOpts)
	key, err := s.FinishPasskey(ctx, admin.ID, token, "Phone", []byte(created))
	if err != nil {
		t.Fatalf("finish: %v", err)
	}
	if _, err := s.FinishPasskey(ctx, admin.ID, token, "Phone", []byte(created)); !errors.Is(err, ErrPasskeyFailed) {
		t.Fatalf("reused ceremony: got %v", err)
	}
	device.AddCredential(cred)
	keys, err := s.Passkeys(ctx, admin.ID)
	if err != nil || len(keys) != 1 || keys[0].Name != "Phone" || keys[0].RPID != "localhost" {
		t.Fatalf("passkeys: %+v %v", keys, err)
	}

	var session string
	login := func(rp virtualwebauthn.RelyingParty) (*User, error) {
		options, token, err := s.BeginPasskeyLogin(site, Client{IP: "127.0.0.1"})
		if err != nil {
			t.Fatal(err)
		}
		asOpts, err := virtualwebauthn.ParseAssertionOptions(string(options))
		if err != nil {
			t.Fatal(err)
		}
		signed := virtualwebauthn.CreateAssertionResponse(rp, device, cred, *asOpts)
		var u *User
		session, u, err = s.FinishPasskeyLogin(ctx, token, []byte(signed), Client{IP: "127.0.0.1"})
		return u, err
	}
	u, err := login(rp)
	if err != nil || u.ID != admin.ID {
		t.Fatalf("login: %+v %v", u, err)
	}
	byKey := session
	byPassword, err := s.StartSession(ctx, admin.ID, Client{})
	if err != nil {
		t.Fatal(err)
	}
	// Signed for another site: refused.
	if _, err := login(virtualwebauthn.RelyingParty{ID: rp.ID, Name: rp.Name, Origin: "http://evil.test"}); !errors.Is(err, ErrPasskeyFailed) {
		t.Fatalf("wrong origin: got %v", err)
	}

	if _, err := s.RemovePasskey(ctx, admin.ID, key.ID); err != nil {
		t.Fatal(err)
	}
	// The key's sessions end with it; others stay.
	if _, err := s.Authenticate(ctx, byKey); !errors.Is(err, ErrNotAuthenticated) {
		t.Fatalf("session of a removed key: %v", err)
	}
	if _, err := s.Authenticate(ctx, byPassword); err != nil {
		t.Fatalf("password session ended: %v", err)
	}
	if _, err := s.RemovePasskey(ctx, admin.ID, key.ID); !errors.Is(err, ErrPasskeyNotFound) {
		t.Fatalf("remove twice: got %v", err)
	}
	if _, err := login(rp); !errors.Is(err, ErrPasskeyFailed) {
		t.Fatalf("removed key: got %v", err)
	}
}

// TestCeremoniesFull keeps taking logins once full, pushing out the oldest
// login and never a registration.
func TestCeremoniesFull(t *testing.T) {
	var c ceremonies
	soon := time.Now().Add(ceremonyTTL)
	first, err := c.put(ceremony{userID: 7, expires: soon})
	if err != nil {
		t.Fatal(err)
	}
	oldest, _ := c.put(ceremony{expires: soon.Add(-time.Minute)})
	for i := range maxCeremonies {
		if _, err := c.put(ceremony{expires: soon.Add(time.Duration(i) * time.Millisecond)}); err != nil {
			t.Fatalf("login %d: %v", i, err)
		}
	}
	if _, ok := c.take(first); !ok {
		t.Error("a registration was pushed out")
	}
	if _, ok := c.take(oldest); ok {
		t.Error("the oldest login is still there")
	}
}

// A flood of logins from one address pushes out its own, not another's.
func TestCeremoniesPerAddress(t *testing.T) {
	var c ceremonies
	soon := time.Now().Add(ceremonyTTL)
	friend, err := c.put(ceremony{ip: "192.0.2.1", expires: soon})
	if err != nil {
		t.Fatal(err)
	}
	firstFlood, _ := c.put(ceremony{ip: "203.0.113.9", expires: soon})
	for i := range maxCeremonies * 2 {
		if _, err := c.put(ceremony{ip: "203.0.113.9", expires: soon.Add(time.Duration(i+1) * time.Millisecond)}); err != nil {
			t.Fatalf("login %d: %v", i, err)
		}
	}
	if _, ok := c.take(friend); !ok {
		t.Error("a flood from another address pushed out a friend's login")
	}
	if _, ok := c.take(firstFlood); ok {
		t.Error("the flood keeps more than its share")
	}
	if n := len(c.open); n != maxCeremoniesPerAddress {
		t.Errorf("%d logins open from one address", n)
	}
}

// The admin can take away every passkey of an account that may have been
// taken over; the list of users counts them.
func TestRemovePasskeys(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	admin, err := s.Setup(ctx, "aaron", "Aaron", goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range []int64{admin.ID, admin.ID} {
		if _, err := s.db.Exec(`INSERT INTO passkeys (user_id, name, rp_id, credential_id, credential, created_at)
			VALUES (?, 'x', 'localhost', ?, '{}', 0)`, id, []byte{byte(i)}); err != nil {
			t.Fatal(err)
		}
	}
	users, err := s.ListUsers(ctx)
	if err != nil || users[0].Passkeys != 2 {
		t.Fatalf("users: %+v %v", users, err)
	}
	if n, err := s.RemovePasskeys(ctx, admin.ID); err != nil || n != 2 {
		t.Fatalf("removed %d: %v", n, err)
	}
	if list, err := s.Passkeys(ctx, admin.ID); err != nil || len(list) != 0 {
		t.Fatalf("left: %+v %v", list, err)
	}
	if _, err := s.RemovePasskeys(ctx, admin.ID+99); err == nil {
		t.Fatal("removed the passkeys of nobody")
	}
}

// A new password may take every passkey along, and the devices signed in
// with one, but not the device it is changed on, signed in with one too.
func TestChangePasswordRemovesPasskeys(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	admin, err := s.Setup(ctx, "aaron", "Aaron", goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO passkeys (id, user_id, name, rp_id, credential_id, credential, created_at)
		VALUES (1, ?, 'x', 'localhost', x'01', '{}', 0)`, admin.ID); err != nil {
		t.Fatal(err)
	}
	here, _, _ := login(s, ctx, "aaron", goodPassword, Client{})
	if _, err := s.db.Exec(`UPDATE sessions SET passkey_id = 1`); err != nil {
		t.Fatal(err)
	}
	if err := s.ChangePassword(ctx, admin.ID, goodPassword, "another-good-password-7", false, here, Client{}); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.Passkeys(ctx, admin.ID); len(list) != 1 {
		t.Fatalf("kept unasked: %+v", list)
	}
	if err := s.ChangePassword(ctx, admin.ID, "another-good-password-7", "a third good password", true, here, Client{}); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.Passkeys(ctx, admin.ID); len(list) != 0 {
		t.Fatalf("left: %+v", list)
	}
	if _, err := s.Authenticate(ctx, here); err != nil {
		t.Fatalf("this device signed out: %v", err)
	}
}
