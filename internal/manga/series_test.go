package manga

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronlin0122/hako/internal/library"
)

// TestSeriesFolderClash checks that a new series does not share a folder
// with one whose name differs only in case, or with a folder left on disk.
func TestSeriesFolderClash(t *testing.T) {
	ctx := context.Background()
	s := progressDB(t)
	s.lib = library.NewService(s.db)
	if _, err := s.lib.SetRoot(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	root, err := s.root(ctx)
	if err != nil {
		t.Fatal(err)
	}
	folderOf := func(id int64) string {
		var f string
		if err := s.db.QueryRow(`SELECT folder FROM manga WHERE id = ?`, id).Scan(&f); err != nil {
			t.Fatal(err)
		}
		return f
	}
	src := t.TempDir()

	first, err := s.saveSeries(ctx, metadata{title: "NANA", date: "2000-01-01"}, src)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.saveSeries(ctx, metadata{title: "Nana", date: "2000-01-01"}, src)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := folderOf(first), folderOf(second); a == b || b != "Nana (2000) 2" {
		t.Errorf("folders %q and %q, want the second as Nana (2000) 2", a, b)
	}

	// A folder a removed series left behind.
	if err := os.MkdirAll(filepath.Join(root, "Left (2001)"), 0o755); err != nil {
		t.Fatal(err)
	}
	left, err := s.saveSeries(ctx, metadata{title: "Left", date: "2001-01-01"}, src)
	if err != nil {
		t.Fatal(err)
	}
	if got := folderOf(left); got != "Left (2001) 2" {
		t.Errorf("folder %q, want Left (2001) 2", got)
	}
	// Unless the volumes come from that very folder.
	if err := os.MkdirAll(filepath.Join(root, "Here (2002)"), 0o755); err != nil {
		t.Fatal(err)
	}
	here, err := s.saveSeries(ctx, metadata{title: "Here", date: "2002-01-01"}, filepath.Join(root, "Here (2002)"))
	if err != nil {
		t.Fatal(err)
	}
	if got := folderOf(here); got != "Here (2002)" {
		t.Errorf("folder %q, want Here (2002)", got)
	}
}
