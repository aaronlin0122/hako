package manga

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/place"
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
	lib, err := s.root(ctx)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(lib, library.MangaDir)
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
	if a, b := folderOf(first), folderOf(second); a == b || b != "漫畫/Nana (2000) 2" {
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
	if got := folderOf(left); got != "漫畫/Left (2001) 2" {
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
	if got := folderOf(here); got != "漫畫/Here (2002)" {
		t.Errorf("folder %q, want Here (2002)", got)
	}
}

// TestMovedVolumeRecorded checks that a volume moved on a run cut short
// before it was recorded is recorded on the next run.
func TestMovedVolumeRecorded(t *testing.T) {
	ctx := context.Background()
	s := progressDB(t)
	addSeries(t, s.db, 1, 0, 0)
	series, err := s.seriesByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	root, src := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, series.folder), 0o755); err != nil {
		t.Fatal(err)
	}
	// Moved, then the run stopped.
	it := ImportItem{Source: filepath.Join(src, "v2.cbz"), Number: 2}
	if err := os.WriteFile(filepath.Join(root, series.folder, "v2.cbz"), []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := s.importOne(ctx, root, series, place.ModeMove, it)
	if err != nil {
		t.Fatal(err)
	}
	var path, format string
	if err := s.db.QueryRow(`SELECT path, format FROM manga_volumes WHERE id = ?`, id).Scan(&path, &format); err != nil {
		t.Fatal(err)
	}
	if path != series.folder+"/v2.cbz" || format != "zip" {
		t.Errorf("recorded %q as %q", path, format)
	}
	// Run again: the same volume.
	if again, err := s.importOne(ctx, root, series, place.ModeMove, it); err != nil || again != id {
		t.Errorf("again = %d, %v; want %d", again, err, id)
	}
	// A copy whose source is gone is not taken for done.
	gone := ImportItem{Source: filepath.Join(src, "v3.cbz"), Number: 3}
	if err := os.WriteFile(filepath.Join(root, series.folder, "v3.cbz"), []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.importOne(ctx, root, series, place.ModeCopy, gone); err == nil {
		t.Error("a copy with no source was recorded")
	}
}

// Two folders of pictures of one name, from different places, stay two
// volumes: the second is not poured into the first.
func TestPictureFoldersNotMerged(t *testing.T) {
	ctx := context.Background()
	s := progressDB(t)
	addSeries(t, s.db, 1, 0, 0)
	series, err := s.seriesByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	root, src := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, series.folder), 0o755); err != nil {
		t.Fatal(err)
	}
	folder := func(parent, page string) ImportItem {
		dir := filepath.Join(src, parent, "第1卷")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, page), []byte(parent), 0o644); err != nil {
			t.Fatal(err)
		}
		return ImportItem{Source: dir, Number: 1}
	}
	a, b := folder("A", "001.jpg"), folder("B", "002.jpg")
	first, err := s.importOne(ctx, root, series, place.ModeCopy, a)
	if err != nil {
		t.Fatal(err)
	}
	// Run again, the same folder is the same volume.
	if again, err := s.importOne(ctx, root, series, place.ModeCopy, a); err != nil || again != first {
		t.Fatalf("again = %d, %v; want %d", again, err, first)
	}
	if _, err := s.importOne(ctx, root, series, place.ModeCopy, b); !errors.Is(err, place.ErrTaken) {
		t.Fatalf("second folder of the name: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, series.folder, "第1卷", "002.jpg")); err == nil {
		t.Fatal("folders merged")
	}
}
