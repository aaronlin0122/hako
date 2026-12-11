package appearance

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/aaronlin0122/hako/internal/db"
)

func TestAccent(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()
	s := New(conn)

	if a, err := s.Accent(ctx); err != nil || a != "vermilion" {
		t.Fatalf("default: %q %v", a, err)
	}
	if err := s.SetAccent(ctx, "blue"); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.Accent(ctx); a != "blue" {
		t.Errorf("chosen: %q", a)
	}
	if err := s.SetAccent(ctx, "chartreuse"); !errors.Is(err, ErrUnknownAccent) {
		t.Errorf("unknown: %v", err)
	}
	// One no longer offered reads as the default.
	if _, err := conn.Exec(`UPDATE settings SET value = 'beige' WHERE key = 'accent'`); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.Accent(ctx); a != "vermilion" {
		t.Errorf("withdrawn: %q", a)
	}
}
