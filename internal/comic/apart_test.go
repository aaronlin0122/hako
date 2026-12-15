package comic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// The test binary stands in for hako as the process making a view.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == ChildCommand {
		if os.Getenv("HAKO_TEST_CRASH") != "" {
			// A page made, then out of memory: no word said.
			_ = os.MkdirAll(newDir(os.Args[3]), 0o755)
			_ = os.WriteFile(filepath.Join(newDir(os.Args[3]), "p0.jpg"), []byte("page"), 0o644)
			os.Exit(2)
		}
		if RunChild(os.Args[2:]) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestBuildViewApart(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	os.MkdirAll(src, 0o755)
	os.WriteFile(filepath.Join(src, "1.jpg"), page(t, 5, true), 0o644)
	os.WriteFile(filepath.Join(src, "2.jpg"), page(t, 6, true), 0o644)
	view := filepath.Join(dir, "view")
	var done, total int
	pages, err := BuildViewApart(ctx, os.Args[0], src, view, func(d, n int) { done, total = d, n })
	if err != nil || len(pages) != 2 || done != 2 || total != 2 {
		t.Fatalf("pages %v, %d of %d, %v", pages, done, total, err)
	}

	// A failure the process names comes back as itself.
	empty := filepath.Join(dir, "empty")
	os.MkdirAll(empty, 0o755)
	if _, err := BuildViewApart(ctx, os.Args[0], empty, view, nil); !errors.Is(err, ErrNoPages) {
		t.Errorf("no pages: got %v", err)
	}

	// One that dies says nothing: the volume is unreadable, and hako goes on.
	t.Setenv("HAKO_TEST_CRASH", "1")
	if _, err := BuildViewApart(ctx, os.Args[0], src, view, nil); !errors.Is(err, ErrUnreadable) {
		t.Errorf("crashed: got %v", err)
	}
	if _, err := os.Stat(newDir(view)); err == nil {
		t.Error("pages of the crashed process left behind")
	}
}
