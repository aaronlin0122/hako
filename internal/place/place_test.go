package place

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPlace(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	t.Run("link keeps the source and survives its deletion", func(t *testing.T) {
		src, dst := filepath.Join(dir, "a.mp4"), filepath.Join(dir, "lib", "a.mp4")
		writeFile(t, src, "video-a")
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		got, err := Place(ctx, src, dst, ModeLink, nil)
		if err != nil || got != StorageHardlink {
			t.Fatalf("place = %v, %v", got, err)
		}
		if again, err := Place(ctx, src, dst, ModeLink, nil); err != nil || again != StorageHardlink {
			t.Fatalf("second place = %v, %v", again, err)
		}
		_ = os.Remove(src)
		if readFile(t, dst) != "video-a" {
			t.Fatal("hard link lost its content")
		}
	})

	t.Run("copy leaves both", func(t *testing.T) {
		src, dst := filepath.Join(dir, "b.mp4"), filepath.Join(dir, "lib", "b.mp4")
		writeFile(t, src, "video-b")
		var n int64
		got, err := Place(ctx, src, dst, ModeCopy, func(k int64) { n += k })
		if err != nil || got != StorageCopy || n != 7 {
			t.Fatalf("place = %v, %v, %d bytes", got, err, n)
		}
		if readFile(t, src) != "video-b" || readFile(t, dst) != "video-b" {
			t.Fatal("copy content wrong")
		}
		if _, err := os.Stat(dst + ".hako-part"); !os.IsNotExist(err) {
			t.Fatal("temporary file left behind")
		}
	})

	t.Run("move removes the source", func(t *testing.T) {
		src, dst := filepath.Join(dir, "c.mp4"), filepath.Join(dir, "lib", "c.mp4")
		writeFile(t, src, "video-c")
		got, err := Place(ctx, src, dst, ModeMove, nil)
		if err != nil || got != StorageMove {
			t.Fatalf("place = %v, %v", got, err)
		}
		if _, err := os.Stat(src); !os.IsNotExist(err) {
			t.Fatal("source still there")
		}
		if readFile(t, dst) != "video-c" {
			t.Fatal("moved content wrong")
		}
	})

	t.Run("move across volumes copies, checks and deletes", func(t *testing.T) {
		rename = func(string, string) error { return &os.LinkError{Op: "rename", Err: crossDevice} }
		defer func() { rename = os.Rename }()
		src, dst := filepath.Join(dir, "g.mp4"), filepath.Join(dir, "lib", "g.mp4")
		writeFile(t, src, "video-g")
		got, err := Place(ctx, src, dst, ModeMove, nil)
		if err != nil || got != StorageMove {
			t.Fatalf("place = %v, %v", got, err)
		}
		if _, err := os.Stat(src); !os.IsNotExist(err) {
			t.Fatal("source still there")
		}
		if readFile(t, dst) != "video-g" {
			t.Fatal("moved content wrong")
		}
	})

	t.Run("a move refused on the same volume is not copied", func(t *testing.T) {
		rename = func(string, string) error { return &os.LinkError{Op: "rename", Err: os.ErrPermission} }
		defer func() { rename = os.Rename }()
		src, dst := filepath.Join(dir, "h.mp4"), filepath.Join(dir, "lib", "h.mp4")
		writeFile(t, src, "video-h")
		if _, err := Place(ctx, src, dst, ModeMove, nil); err == nil {
			t.Fatal("moved a file the system refused to move")
		}
		if _, err := os.Stat(dst); !os.IsNotExist(err) {
			t.Fatal("copied instead")
		}
		if readFile(t, src) != "video-h" {
			t.Fatal("source touched")
		}
	})

	t.Run("a different file at the target is not overwritten", func(t *testing.T) {
		src, dst := filepath.Join(dir, "d.mp4"), filepath.Join(dir, "lib", "d.mp4")
		writeFile(t, src, "video-d")
		writeFile(t, dst, "something else")
		if _, err := Place(ctx, src, dst, ModeCopy, nil); err == nil {
			t.Fatal("overwrote another file")
		}
		if readFile(t, dst) != "something else" {
			t.Fatal("target changed")
		}
	})

	t.Run("a broken symbolic link is replaced", func(t *testing.T) {
		src, dst := filepath.Join(dir, "e.mp4"), filepath.Join(dir, "lib", "e.mp4")
		writeFile(t, src, "video-e")
		if err := os.Symlink(filepath.Join(dir, "gone.mp4"), dst); err != nil {
			t.Skip("symlinks not available:", err)
		}
		if _, err := Place(ctx, src, dst, ModeLink, nil); err != nil {
			t.Fatal(err)
		}
		if readFile(t, dst) != "video-e" {
			t.Fatal("link not replaced")
		}
	})

	t.Run("cancelled copy leaves nothing", func(t *testing.T) {
		src, dst := filepath.Join(dir, "f.mp4"), filepath.Join(dir, "lib", "f.mp4")
		writeFile(t, src, "video-f")
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := Place(cctx, src, dst, ModeCopy, nil); err == nil {
			t.Fatal("cancelled copy succeeded")
		}
		for _, p := range []string{dst, dst + ".hako-part"} {
			if _, err := os.Stat(p); !os.IsNotExist(err) {
				t.Fatalf("%s left behind", p)
			}
		}
	})
}

func TestMoveOntoItselfAndEmptyDirs(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "a", "b", "x.bin")
	if err := os.MkdirAll(filepath.Join(dir, "a", "b", "c"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if st, err := Place(context.Background(), f, f, ModeMove, nil); err != nil || st != StorageMove {
		t.Fatalf("move onto itself: %v %v", st, err)
	}
	RemoveEmptyDirs(filepath.Join(dir, "a"))
	if _, err := os.Stat(f); err != nil {
		t.Fatal("a folder with a file was removed")
	}
	if _, err := os.Stat(filepath.Join(dir, "a", "b", "c")); err == nil {
		t.Fatal("empty folder kept")
	}
	if err := os.Remove(f); err != nil {
		t.Fatal(err)
	}
	RemoveEmptyDirs(filepath.Join(dir, "a"))
	if _, err := os.Stat(filepath.Join(dir, "a")); err == nil {
		t.Fatal("emptied folder kept")
	}
}

// A file as long as the one already there but different is not taken for
// a finished copy: a move keeps it, and says so.
func TestSameSizeDifferentFile(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "new.ass"), filepath.Join(dir, "old.ass")
	if err := os.WriteFile(src, []byte("fixed line"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("typo'd line"[:10]), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []Mode{ModeCopy, ModeMove} {
		if _, err := Place(context.Background(), src, dst, mode, nil); err == nil {
			t.Errorf("%s over a different file of the same size", mode)
		}
	}
	if b, err := os.ReadFile(src); err != nil || string(b) != "fixed line" {
		t.Fatalf("source: %q %v", b, err)
	}
}

// Moved where a link to it is, the file takes the link's place.
func TestMoveOntoLink(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "in", "a.mkv")
	writeFile(t, src, "video")
	dst := filepath.Join(dir, "lib", "a.mkv")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(src, dst); err != nil {
		t.Fatal(err)
	}
	if st, err := Place(context.Background(), src, dst, ModeMove, nil); err != nil || st != StorageMove {
		t.Fatalf("move onto a link: %v %v", st, err)
	}
	if l, err := os.Lstat(dst); err != nil || !l.Mode().IsRegular() || readFile(t, dst) != "video" {
		t.Fatalf("dst after move: %v %v", l, err)
	}
	if _, err := os.Lstat(src); err == nil {
		t.Fatal("source kept")
	}
}
