package auth

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLifetimes(t *testing.T) {
	s, now := newTestService(t)
	ctx := context.Background()
	if _, err := s.Setup(ctx, "aaron", "Aaron", goodPassword); err != nil {
		t.Fatal(err)
	}
	if l, err := s.Lifetimes(ctx); err != nil || l != (Lifetimes{FriendDays: 30, AdminDays: 7}) {
		t.Fatalf("defaults = %+v, %v", l, err)
	}
	for _, bad := range []Lifetimes{{0, 7}, {30, 0}, {366, 7}, {30, 91}} {
		if err := s.SetLifetimes(ctx, bad); !errors.Is(err, ErrInvalidLifetime) {
			t.Errorf("SetLifetimes(%+v) = %v", bad, err)
		}
	}

	token, _, err := login(s, ctx, "aaron", goodPassword, Client{})
	if err != nil {
		t.Fatal(err)
	}
	*now = now.Add(2 * 24 * time.Hour)

	// Shortening the admin lifetime to 1 day ends a session unused for 2.
	if err := s.SetLifetimes(ctx, Lifetimes{FriendDays: 60, AdminDays: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, token); !errors.Is(err, ErrNotAuthenticated) {
		t.Fatalf("shortened session still works: %v", err)
	}

	// A longer lifetime applies to new sessions and to renewals.
	if err := s.SetLifetimes(ctx, Lifetimes{FriendDays: 60, AdminDays: 20}); err != nil {
		t.Fatal(err)
	}
	token, _, _ = login(s, ctx, "aaron", goodPassword, Client{})
	*now = now.Add(15 * 24 * time.Hour)
	if _, err := s.Authenticate(ctx, token); err != nil {
		t.Fatalf("after 15 of 20 days: %v", err)
	}
	*now = now.Add(15 * 24 * time.Hour)
	if _, err := s.Authenticate(ctx, token); err != nil {
		t.Fatalf("renewed session: %v", err)
	}
	if l, _ := s.Lifetimes(ctx); l != (Lifetimes{FriendDays: 60, AdminDays: 20}) {
		t.Fatalf("stored = %+v", l)
	}
}

// A session in use lasts: with a one-day lifetime, used twice a day for a
// week, it never ends.
func TestOneDaySessionInUse(t *testing.T) {
	s, now := newTestService(t)
	ctx := context.Background()
	if _, err := s.Setup(ctx, "aaron", "Aaron", goodPassword); err != nil {
		t.Fatal(err)
	}
	if err := s.SetLifetimes(ctx, Lifetimes{FriendDays: 30, AdminDays: 1}); err != nil {
		t.Fatal(err)
	}
	token, _, err := login(s, ctx, "aaron", goodPassword, Client{})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 14 {
		*now = now.Add(12 * time.Hour)
		if _, err := s.Authenticate(ctx, token); err != nil {
			t.Fatalf("used %d hours in: %v", (i+1)*12, err)
		}
	}
	*now = now.Add(25 * time.Hour)
	if _, err := s.Authenticate(ctx, token); !errors.Is(err, ErrNotAuthenticated) {
		t.Fatalf("a day unused: %v", err)
	}
}
