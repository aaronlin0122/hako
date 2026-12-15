package share

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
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
	if _, err := conn.Exec(`INSERT INTO users (id, username, display_name, password_hash, role, created_at)
		VALUES (1, 'aaron', 'Aaron', 'x', 'admin', 0)`); err != nil {
		t.Fatal(err)
	}
	box, err := secret.OpenBox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(conn, box)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	return s, &now
}

var target = Target{Kind: KindResource, ID: 7}

func TestLinkExpiresAndRevokes(t *testing.T) {
	s, now := newTestService(t)
	ctx := context.Background()

	if _, _, err := s.Create(ctx, 1, target, "2d", "", true); !errors.Is(err, ErrInvalidExpiry) {
		t.Fatalf("bad expiry: got %v", err)
	}
	token, link, err := s.Create(ctx, 1, target, "1d", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if l, err := s.Open(ctx, token, ""); err != nil || l.Target != target {
		t.Fatalf("open: %+v %v", l, err)
	}
	if _, err := s.Open(ctx, token+"x", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("wrong token: got %v", err)
	}
	if links, _ := s.List(ctx, Filter{Target: &target}); len(links) != 1 || links[0].ID != link.ID ||
		links[0].Target != target || links[0].Token != token {
		t.Fatalf("list, with the token to copy again: %+v", links)
	}
	if mine, _ := s.List(ctx, Filter{CreatedBy: 1}); len(mine) != 1 {
		t.Fatalf("its maker's links: %+v", mine)
	}
	if others, _ := s.List(ctx, Filter{CreatedBy: 2}); len(others) != 0 {
		t.Fatalf("someone else's links: %+v", others)
	}
	if all, _ := s.List(ctx, Filter{}); len(all) != 1 || all[0].Target != target {
		t.Fatalf("every live link: %+v", all)
	}
	if other, _ := s.List(ctx, Filter{Target: &Target{Kind: KindResource, ID: target.ID + 1}}); len(other) != 0 {
		t.Fatalf("links to another resource: %+v", other)
	}

	*now = now.Add(24 * time.Hour)
	if _, err := s.Open(ctx, token, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expired: got %v", err)
	}
	if links, _ := s.List(ctx, Filter{Target: &target}); len(links) != 0 {
		t.Fatalf("expired link still listed: %+v", links)
	}
	if links, _ := s.List(ctx, Filter{}); len(links) != 0 {
		t.Fatalf("expired link still listed among all: %+v", links)
	}

	forever, link, err := s.Create(ctx, 1, target, "never", "", true)
	if err != nil || link.ExpiresAt != nil {
		t.Fatalf("never: %+v %v", link, err)
	}
	if err := s.Revoke(ctx, link.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, forever, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("revoked: got %v", err)
	}
}

func TestPasswordGrant(t *testing.T) {
	s, now := newTestService(t)
	ctx := context.Background()
	if _, _, err := s.Create(ctx, 1, target, "7d", "abc", true); !errors.Is(err, ErrPasswordTooShort) {
		t.Fatalf("3 characters: got %v", err)
	}
	if _, _, err := s.Create(ctx, 1, target, "7d", strings.Repeat("密", 65), true); !errors.Is(err, ErrPasswordTooLong) {
		t.Fatalf("65 characters: got %v", err)
	}
	if _, _, err := s.Create(ctx, 1, target, "7d", "密碼四字", true); err != nil {
		t.Fatalf("4 characters: %v", err)
	}
	token, _, err := s.Create(ctx, 1, target, "7d", "secret", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, token, ""); !errors.Is(err, ErrLocked) {
		t.Fatalf("no grant: got %v", err)
	}
	if _, err := s.Unlock(ctx, token, "nope", "1.2.3.4"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong password: got %v", err)
	}
	g, err := s.Unlock(ctx, token, "secret", "1.2.3.4")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, token, g); err != nil {
		t.Fatalf("with grant: %v", err)
	}
	// A cookie planted beside it does not hide it.
	if _, err := s.Open(ctx, token, "planted", g); err != nil {
		t.Fatalf("with a planted grant first: %v", err)
	}
	other, _, _ := s.Create(ctx, 1, target, "7d", "secret", true)
	if _, err := s.Open(ctx, other, g); !errors.Is(err, ErrLocked) {
		t.Fatalf("grant reused on another link: got %v", err)
	}

	for range freeAttempts {
		_, _ = s.Unlock(ctx, token, "nope", "5.6.7.8")
	}
	if _, err := s.Unlock(ctx, token, "secret", "5.6.7.8"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("after %d failures: got %v", freeAttempts, err)
	}
	// The link stays open to everyone else.
	if _, err := s.Unlock(ctx, token, "secret", "9.9.9.9"); err != nil {
		t.Fatalf("other address: %v", err)
	}
	*now = now.Add(firstLock + time.Second)
	if _, err := s.Unlock(ctx, token, "nope", "5.6.7.8"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("after the first lock: got %v", err)
	}
	// Each further wrong one locks for twice as long.
	*now = now.Add(firstLock + time.Second)
	if _, err := s.Unlock(ctx, token, "secret", "5.6.7.8"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("second lock over too soon: got %v", err)
	}
	*now = now.Add(firstLock)
	if _, err := s.Unlock(ctx, token, "secret", "5.6.7.8"); err != nil {
		t.Fatalf("after the second lock: %v", err)
	}
	// The right password cleared the record.
	if _, err := s.Unlock(ctx, token, "nope", "5.6.7.8"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("record not cleared: got %v", err)
	}

	// One IPv6 /56 is one address.
	for i := range freeAttempts {
		_, _ = s.Unlock(ctx, token, "nope", fmt.Sprintf("2001:db8:0:%x::1", i+1))
	}
	if _, err := s.Unlock(ctx, token, "secret", "2001:db8:0:ff::1"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("another /64 in the same /56: got %v", err)
	}
	if _, err := s.Unlock(ctx, token, "secret", "2001:db8:0:100::1"); err != nil {
		t.Fatalf("the next /56: %v", err)
	}
	// Guesses sent together each count; many addresses at once lock only
	// themselves.
	var wg sync.WaitGroup
	for i := range 3 * freeAttempts {
		wg.Go(func() { _, _ = s.Unlock(ctx, token, "nope", fmt.Sprintf("10.0.0.%d", i%3)) })
	}
	wg.Wait()
	if _, err := s.Unlock(ctx, token, "secret", "10.0.0.2"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("guesses sent together: got %v", err)
	}
	if _, err := s.Unlock(ctx, token, "secret", "192.0.2.1"); err != nil {
		t.Fatalf("link locked for everyone: %v", err)
	}
	// Past maxPerLink addresses for a link, the one that guessed longest ago goes.
	for i := range maxPerLink + 1 {
		*now = now.Add(time.Millisecond)
		s.reserve(failureKey{0, fmt.Sprint(i)})
	}
	if s.perLink[0] != maxPerLink {
		t.Errorf("%d records kept for the link, want at most %d", s.perLink[0], maxPerLink)
	}
	if _, ok := s.failures[failureKey{0, "0"}]; ok {
		t.Error("the oldest record was kept")
	}
	locked := 0
	for k := range s.failures {
		if k.ip == "10.0.0.2" {
			locked++
		}
	}
	if locked != 1 {
		t.Error("a locked address was let go to make room")
	}
	// Full of locked addresses, a new one waits instead, for that link
	// alone: one guesser with many addresses does not lock the others.
	for _, f := range s.failures {
		f.until = now.Add(time.Hour)
	}
	if _, ok := s.reserve(failureKey{0, "new"}); ok || s.perLink[0] != maxPerLink {
		t.Errorf("a new address took a locked one's place: %v, %d records", ok, s.perLink[0])
	}
	if _, ok := s.reserve(failureKey{1, "new"}); !ok {
		t.Error("a new address waits on another link")
	}
	s.release(failureKey{1, "new"})
	// A day after its last wrong password, an address is forgotten.
	*now = now.Add(failureMemory + maxLock)
	_, _ = s.Unlock(ctx, token, "secret", "203.0.113.1")
	if len(s.failures) != 0 {
		t.Errorf("%d records kept after a day", len(s.failures))
	}
}

func TestDisabledMaker(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	token, _, _ := s.Create(ctx, 1, target, "7d", "", true)
	if _, err := s.db.Exec(`UPDATE users SET disabled_at = 1 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, token, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a disabled maker's link: got %v", err)
	}
	if _, err := s.db.Exec(`UPDATE users SET disabled_at = NULL WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, token, ""); err != nil {
		t.Fatalf("enabled again: %v", err)
	}
}

func TestMakerWithoutAccess(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	// Mika's one role lets her make links and download resources.
	for _, q := range []string{
		`UPDATE roles SET anime_access = 0, manga_access = 0, resources_access = 0 WHERE base`,
		`INSERT INTO users (id, username, display_name, password_hash, role, created_at) VALUES (2, 'mika', 'Mika', 'x', 'friend', 0)`,
		`INSERT INTO roles (id, name, resources_access, can_share, created_at) VALUES (10, 'm', 2, 1, 0)`,
		`INSERT INTO user_roles (user_id, role_id) VALUES (2, 10)`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	token, _, err := s.Create(ctx, 2, target, "never", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, token, ""); err != nil {
		t.Fatalf("a friend's link: %v", err)
	}
	if _, err := s.db.Exec(`UPDATE roles SET resources_access = 0 WHERE id = 10`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, token, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("link of a friend no longer let use resources: got %v", err)
	}
	if _, err := s.db.Exec(`UPDATE roles SET resources_access = 1 WHERE id = 10`); err != nil {
		t.Fatal(err)
	}
	// Let only view, the maker's link that lets its guests download waits;
	// one that does not still opens.
	if _, err := s.Open(ctx, token, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("download link of a friend let only view: got %v", err)
	}
	viewToken, _, err := s.Create(ctx, 2, target, "never", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, viewToken, ""); err != nil {
		t.Fatalf("view link of a friend let view: %v", err)
	}
	if _, err := s.db.Exec(`UPDATE roles SET resources_access = 2, can_share = 0 WHERE id = 10`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, token, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("link of a friend no longer let make links: got %v", err)
	}
	if _, err := s.db.Exec(`UPDATE roles SET can_share = 1 WHERE id = 10`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, token, ""); err != nil {
		t.Fatalf("let in again: %v", err)
	}
	// Marked R18, it waits for a maker who may see that.
	if _, err := s.db.Exec(`INSERT INTO resources (id, title, category, status, folder, created_by, created_at,
			updated_at, r18) VALUES (?, 'x', 'other', 'published', 'x', 2, 0, 0, 1)`, target.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, token, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("R18 link of a friend who may not see R18: got %v", err)
	}
	if links, err := s.List(ctx, Filter{CreatedBy: 2}); err != nil || len(links) != 2 || !links[0].Paused || !links[1].Paused {
		t.Fatalf("listed as paused: %+v %v", links, err)
	}
	if _, err := s.db.Exec(`UPDATE roles SET can_r18 = 1 WHERE id = 10`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, token, ""); err != nil {
		t.Fatalf("let see R18: %v", err)
	}
	if links, err := s.List(ctx, Filter{CreatedBy: 2}); err != nil || len(links) != 2 || links[0].Paused || links[1].Paused {
		t.Fatalf("listed as live: %+v %v", links, err)
	}
	// The admin's links do not depend on levels.
	admin, _, _ := s.Create(ctx, 1, Target{Kind: KindAnime, ID: 3}, "7d", "", true)
	if _, err := s.Open(ctx, admin, ""); err != nil {
		t.Fatalf("the admin's link: %v", err)
	}
}

func TestDeleteFor(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	token, _, _ := s.Create(ctx, 1, target, "7d", "", true)
	if err := s.DeleteFor(ctx, target); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, token, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("deleted: got %v", err)
	}
}

func TestUpdateKeepsTheAddress(t *testing.T) {
	s, now := newTestService(t)
	ctx := context.Background()
	manga := Target{Kind: KindManga, ID: 3}
	token, link, err := s.Create(ctx, 1, manga, "1d", "芝麻開門", false)
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.Unlock(ctx, token, "芝麻開門", "1.2.3.4")
	if err != nil {
		t.Fatal(err)
	}
	never, none, yes := "never", "", true
	if err := s.Update(ctx, link.ID, Change{Expiry: &never, Password: &none, CanDownload: &yes}); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(48 * time.Hour)
	l, err := s.Open(ctx, token, "")
	if err != nil || l.ExpiresAt != nil || l.HasPassword || !l.CanDownload {
		t.Fatalf("changed link: %+v %v", l, err)
	}
	// A new password ends what browsers kept from the old one.
	pw := "新的密碼"
	if err := s.Update(ctx, link.ID, Change{Password: &pw}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, token, g); !errors.Is(err, ErrLocked) {
		t.Fatalf("old grant after a new password: %v", err)
	}
	short, bad := "abc", "2d"
	if err := s.Update(ctx, link.ID, Change{Password: &short}); !errors.Is(err, ErrPasswordTooShort) {
		t.Fatalf("short password: %v", err)
	}
	if err := s.Update(ctx, link.ID, Change{Expiry: &bad}); !errors.Is(err, ErrInvalidExpiry) {
		t.Fatalf("bad expiry: %v", err)
	}

	// A public link changes only whether its visitors save the files.
	pub, err := s.MakePublic(ctx, 1, target, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Update(ctx, pub.ID, Change{Expiry: &never}); !errors.Is(err, ErrPublicFixed) {
		t.Fatalf("public expiry: %v", err)
	}
	no := false
	if err := s.Update(ctx, pub.ID, Change{CanDownload: &no}); err != nil {
		t.Fatal(err)
	}
	if again, err := s.MakePublic(ctx, 1, target, true); err != nil || again.ID != pub.ID || again.CanDownload {
		t.Fatalf("public link kept: %+v %v", again, err)
	}
	if err := s.MakePrivate(ctx, target); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(ctx, pub.ID, Change{CanDownload: &yes}); !errors.Is(err, ErrLinkNotFound) {
		t.Fatalf("revoked link changed: %v", err)
	}
	// Made public twice at once: both get the one link.
	var wg sync.WaitGroup
	ids := make([]int64, 8)
	for i := range ids {
		wg.Go(func() {
			l, err := s.MakePublic(ctx, 1, target, true)
			if err != nil {
				t.Errorf("made public at once: %v", err)
				return
			}
			ids[i] = l.ID
		})
	}
	wg.Wait()
	for _, id := range ids {
		if id != ids[0] {
			t.Fatalf("two public links: %v", ids)
		}
	}
	if err := s.MakePrivate(ctx, target); err != nil {
		t.Fatal(err)
	}
}

func TestOpenLinksCapped(t *testing.T) {
	s, now := newTestService(t)
	ctx := context.Background()
	expires := now.Add(time.Hour).Unix()
	for i := range maxLinks {
		if _, err := s.db.Exec(`INSERT INTO share_links (token_hash, target_kind, target_id, created_by, created_at,
			expires_at) VALUES (?, 'resource', 7, 1, 0, ?)`, fmt.Sprint(i), expires); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := s.Create(ctx, 1, target, "1d", "", true); !errors.Is(err, ErrTooManyLinks) {
		t.Fatalf("one past the cap: got %v", err)
	}
	*now = now.Add(time.Hour)
	if _, _, err := s.Create(ctx, 1, target, "1d", "", true); err != nil {
		t.Fatalf("expired links do not count: %v", err)
	}
}
