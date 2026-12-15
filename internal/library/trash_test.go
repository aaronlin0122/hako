package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTrashOwn(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "series")
	put := func(rel string) string {
		t.Helper()
		p := filepath.Join(folder, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(rel), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	vol := put("Vol 01/001.jpg")
	put("Vol 01/002.jpg")
	file := put("Vol 02.cbz")
	extra := put("畫集/01.png")
	own := []string{filepath.Dir(vol), file}

	// Something in the way of the trash: nothing moves.
	blocked := filepath.Join(dir, "blocked")
	if err := os.WriteFile(blocked, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := TrashOwn(folder, own, filepath.Join(blocked, "x")); err == nil {
		t.Fatal("moved into a file")
	}
	for _, p := range []string{vol, file, extra} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("not put back: %v", err)
		}
	}

	trash := filepath.Join(dir, "trash", "1-manga-1")
	if err := TrashOwn(folder, own, trash); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(trash, "Vol 01", "002.jpg"), filepath.Join(trash, "Vol 02.cbz"), extra} {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Dir(vol)); !os.IsNotExist(err) {
		t.Fatalf("volume folder left: %v", err)
	}

	// Once only its own files are left, the folder goes whole.
	if err := TrashOwn(folder, []string{extra}, filepath.Join(dir, "trash", "2-manga-1")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatalf("folder left: %v", err)
	}
}
