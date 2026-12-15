package auth

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/secret"
)

func newTestService(t *testing.T) (*Service, *time.Time) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	box, err := secret.OpenBox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(conn, box)
	s.homePause = 0
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	return s, &now
}

const goodPassword = "correct horse battery"

func TestSetupOnlyOnce(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()

	if req, _ := s.SetupRequired(ctx); !req {
		t.Fatal("empty database should require setup")
	}
	admin, err := s.Setup(ctx, "Aaron", "Aaron", goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	if !admin.IsAdmin() || admin.Username != "aaron" {
		t.Fatalf("unexpected admin %+v", admin)
	}
	if _, err := s.Setup(ctx, "other", "Other", goodPassword); !errors.Is(err, ErrAlreadySetUp) {
		t.Fatalf("second setup: got %v, want ErrAlreadySetUp", err)
	}
	if req, _ := s.SetupRequired(ctx); req {
		t.Fatal("setup should no longer be required")
	}
}

func TestValidation(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	cases := []struct {
		user, name, pw string
		want           error
	}{
		{"ab", "x", goodPassword, ErrInvalidUsername},
		{"has space", "x", goodPassword, ErrInvalidUsername},
		{"aaron", "", goodPassword, ErrInvalidDisplayName},
		{"aaron", "Aaron", "short", ErrPasswordTooShort},
		{"aaron", "Aaron", "十二個中文字也算十二個字吧", nil},
	}
	for _, c := range cases {
		_, err := s.Setup(ctx, c.user, c.name, c.pw)
		if !errors.Is(err, c.want) {
			t.Errorf("Setup(%q,%q,%q) = %v, want %v", c.user, c.name, c.pw, err, c.want)
		}
	}
}

func TestLoginAndSessions(t *testing.T) {
	s, now := newTestService(t)
	ctx := context.Background()
	if _, err := s.Setup(ctx, "aaron", "Aaron", goodPassword); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct{ user, pw string }{{"aaron", "wrong password!!"}, {"nobody", goodPassword}} {
		if _, _, err := login(s, ctx, c.user, c.pw, Client{UserAgent: "ua"}); !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("Login(%s) = %v, want ErrInvalidCredentials", c.user, err)
		}
	}

	token, u, err := login(s, ctx, " AARON ", goodPassword, Client{UserAgent: "ua"})
	if err != nil {
		t.Fatal(err)
	}
	if u.LastLoginAt == nil {
		t.Error("last login should be recorded")
	}
	if got, err := s.Authenticate(ctx, token); err != nil || got.ID != u.ID {
		t.Fatalf("Authenticate = %v, %v", got, err)
	}
	if _, err := s.Authenticate(ctx, "not-a-token"); !errors.Is(err, ErrNotAuthenticated) {
		t.Errorf("unknown token: %v", err)
	}

	// Admin sessions last 7 days, sliding: use it after 6 days, then it is
	// still valid 6 days later.
	*now = now.Add(6 * 24 * time.Hour)
	if _, err := s.Authenticate(ctx, token); err != nil {
		t.Fatalf("after 6 days: %v", err)
	}
	*now = now.Add(6 * 24 * time.Hour)
	if _, err := s.Authenticate(ctx, token); err != nil {
		t.Fatalf("sliding renewal failed: %v", err)
	}
	*now = now.Add(8 * 24 * time.Hour)
	if _, err := s.Authenticate(ctx, token); !errors.Is(err, ErrNotAuthenticated) {
		t.Fatalf("expired session: %v", err)
	}

	token, _, _ = login(s, ctx, "aaron", goodPassword, Client{UserAgent: "ua"})
	if err := s.Logout(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, token); !errors.Is(err, ErrNotAuthenticated) {
		t.Fatalf("after logout: %v", err)
	}
}

func TestInvites(t *testing.T) {
	s, now := newTestService(t)
	ctx := context.Background()
	admin, err := s.Setup(ctx, "aaron", "Aaron", goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	perms := Permissions{Anime: AccessView, Resources: AccessDownload, R18: true, CanUpload: true, UploadQuotaBytes: 20 << 30}
	token, inv, err := s.CreateInvite(ctx, admin.ID, "表妹", perms)
	if err != nil {
		t.Fatal(err)
	}
	if inv.CreatedBy != "Aaron" || inv.Permissions != perms {
		t.Fatalf("unexpected invite %+v", inv)
	}
	if pending, _ := s.PendingInvites(ctx); len(pending) != 1 {
		t.Fatalf("pending = %d, want 1", len(pending))
	}
	if _, err := s.LookupInvite(ctx, token); err != nil {
		t.Fatal(err)
	}

	if _, err := s.AcceptInvite(ctx, token, "aaron", "Mei", goodPassword); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("taken username: %v", err)
	}
	friend, err := s.AcceptInvite(ctx, token, "mei_c", "Mei", goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	if friend.Role != RoleFriend || !friend.CanUpload || friend.UploadQuotaBytes != 20<<30 {
		t.Fatalf("unexpected friend %+v", friend)
	}
	if _, err := s.AcceptInvite(ctx, token, "mei_d", "Mei", goodPassword); !errors.Is(err, ErrInviteInvalid) {
		t.Fatalf("reused invite: %v", err)
	}

	// Revoked and expired invites are both invalid.
	t2, inv2, _ := s.CreateInvite(ctx, admin.ID, "for Mika", perms)
	if note, err := s.RevokeInvite(ctx, inv2.ID); err != nil || note != "for Mika" {
		t.Fatalf("revoke = %q, %v", note, err)
	}
	if note, err := s.RevokeInvite(ctx, inv2.ID); err != nil || note != "" {
		t.Fatalf("revoke again = %q, %v", note, err)
	}
	if _, err := s.LookupInvite(ctx, t2); !errors.Is(err, ErrInviteInvalid) {
		t.Fatalf("revoked invite: %v", err)
	}
	t3, _, _ := s.CreateInvite(ctx, admin.ID, "", perms)
	*now = now.Add(8 * 24 * time.Hour)
	if _, err := s.LookupInvite(ctx, t3); !errors.Is(err, ErrInviteInvalid) {
		t.Fatalf("expired invite: %v", err)
	}
}

func TestDisableEndsSessions(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	admin, _ := s.Setup(ctx, "aaron", "Aaron", goodPassword)
	token, _, _ := s.CreateInvite(ctx, admin.ID, "", Permissions{})
	friend, err := s.AcceptInvite(ctx, token, "kobayashi", "小林", goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	session, err := s.StartSession(ctx, friend.ID, Client{UserAgent: "ua"})
	if err != nil {
		t.Fatal(err)
	}

	if err := s.SetDisabled(ctx, admin.ID, true); !errors.Is(err, ErrCannotDisableAdmin) {
		t.Fatalf("disable admin: %v", err)
	}
	if err := s.SetDisabled(ctx, friend.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, session); !errors.Is(err, ErrNotAuthenticated) {
		t.Fatalf("disabled user's session: %v", err)
	}
	if _, _, err := login(s, ctx, "kobayashi", goodPassword, Client{UserAgent: "ua"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("disabled login: %v", err)
	}
	users, err := s.ListUsers(ctx)
	if err != nil || len(users) != 2 || !users[0].IsAdmin() || !users[1].Disabled {
		t.Fatalf("ListUsers = %+v, %v", users, err)
	}

	if err := s.SetDisabled(ctx, friend.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := login(s, ctx, "kobayashi", goodPassword, Client{UserAgent: "ua"}); err != nil {
		t.Fatalf("re-enabled login: %v", err)
	}
}

func TestPermissionsAndPasswordReset(t *testing.T) {
	s, now := newTestService(t)
	ctx := context.Background()
	admin, _ := s.Setup(ctx, "aaron", "Aaron", goodPassword)
	token, _, _ := s.CreateInvite(ctx, admin.ID, "", Permissions{})
	friend, err := s.AcceptInvite(ctx, token, "mei", "Mei", goodPassword)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.SetPermissions(ctx, admin.ID, Permissions{}); !errors.Is(err, ErrCannotChangeAdmin) {
		t.Fatalf("change admin: %v", err)
	}
	u, err := s.SetPermissions(ctx, friend.ID, Permissions{CanUpload: true, UploadQuotaBytes: 5 << 30})
	if err != nil || !u.CanUpload || u.Anime != AccessNone || u.Resources != AccessNone || u.R18 || u.UploadQuotaBytes != 5<<30 {
		t.Fatalf("SetPermissions = %+v, %v", u, err)
	}

	if _, _, err := s.CreatePasswordReset(ctx, admin.ID, admin.ID); !errors.Is(err, ErrCannotChangeAdmin) {
		t.Fatalf("reset link for the admin: %v", err)
	}
	session, _ := s.StartSession(ctx, friend.ID, Client{UserAgent: "ua"})
	old, _, _ := s.CreatePasswordReset(ctx, admin.ID, friend.ID)
	reset, expires, err := s.CreatePasswordReset(ctx, admin.ID, friend.ID)
	if err != nil || !expires.Equal(now.Add(24*time.Hour)) {
		t.Fatalf("CreatePasswordReset: %v %v", expires, err)
	}
	if _, err := s.LookupPasswordReset(ctx, old); !errors.Is(err, ErrResetInvalid) {
		t.Fatalf("older link still works: %v", err)
	}
	if u, err := s.LookupPasswordReset(ctx, reset); err != nil || u.ID != friend.ID {
		t.Fatalf("lookup: %+v %v", u, err)
	}
	if _, err := s.ResetPassword(ctx, reset, "short"); !errors.Is(err, ErrPasswordTooShort) {
		t.Fatalf("weak password: %v", err)
	}
	const newPassword = "a brand new passphrase"
	if _, err := s.ResetPassword(ctx, reset, newPassword); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, session); !errors.Is(err, ErrNotAuthenticated) {
		t.Fatalf("old session after reset: %v", err)
	}
	if _, _, err := login(s, ctx, "mei", newPassword, Client{UserAgent: "ua"}); err != nil {
		t.Fatalf("login with new password: %v", err)
	}
	if _, err := s.ResetPassword(ctx, reset, newPassword); !errors.Is(err, ErrResetInvalid) {
		t.Fatalf("link reused: %v", err)
	}

	// A disabled account's link changes nothing.
	off, _, _ := s.CreatePasswordReset(ctx, admin.ID, friend.ID)
	if err := s.SetDisabled(ctx, friend.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LookupPasswordReset(ctx, off); !errors.Is(err, ErrResetInvalid) {
		t.Fatalf("disabled account's link looked up: %v", err)
	}
	if _, err := s.ResetPassword(ctx, off, "another-good-pass-42"); !errors.Is(err, ErrResetInvalid) {
		t.Fatalf("disabled account's link used: %v", err)
	}
	if err := s.SetDisabled(ctx, friend.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := login(s, ctx, "mei", newPassword, Client{}); err != nil {
		t.Fatalf("password changed through a disabled account's link: %v", err)
	}

	// A password changed by its owner voids the links made before.
	before, _, _ := s.CreatePasswordReset(ctx, admin.ID, friend.ID)
	if err := s.ChangePassword(ctx, friend.ID, newPassword, "yet another passphrase", false, "", Client{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LookupPasswordReset(ctx, before); !errors.Is(err, ErrResetInvalid) {
		t.Fatalf("a reset link from before the new password still works: %v", err)
	}

	again, _, _ := s.CreatePasswordReset(ctx, admin.ID, friend.ID)
	*now = now.Add(24 * time.Hour)
	if _, err := s.LookupPasswordReset(ctx, again); !errors.Is(err, ErrResetInvalid) {
		t.Fatalf("expired link: %v", err)
	}
}

// login logs in where no code is needed, returning the session token.
func login(s *Service, ctx context.Context, username, password string, c Client) (string, *User, error) {
	res, err := s.Login(ctx, username, password, c)
	if err != nil {
		return "", nil, err
	}
	if res.Challenge != "" {
		return "", nil, errors.New("a code is needed")
	}
	return res.Token, res.User, nil
}

// A login that checked the password before it changed starts no session
// after the change ended the others.
func TestLoginOutlivedByPasswordChange(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	admin, _ := s.Setup(ctx, "aaron", "Aaron", goodPassword)
	id, hash, err := s.checkPassword(ctx, "aaron", goodPassword)
	if err != nil || id != admin.ID {
		t.Fatal(id, err)
	}
	here, _, _ := login(s, ctx, "aaron", goodPassword, Client{})
	if err := s.ChangePassword(ctx, admin.ID, goodPassword, "another-good-password-7", false, here, Client{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.startSession(ctx, id, Client{}, nil, "password_hash = ?", hash); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("session with the old password: %v", err)
	}
	if _, err := s.startSession(ctx, id, Client{}, nil, "1"); err != nil {
		t.Fatalf("unguarded: %v", err)
	}
}
