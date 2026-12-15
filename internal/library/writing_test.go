package library

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestCheckDownloading checks that a download not yet done is refused: a
// download program's file in a folder, or one beside a file chosen alone.
func TestCheckDownloading(t *testing.T) {
	dir := t.TempDir()
	write := func(name string) string {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	done := write("done/01.mkv")
	write("done/02.mkv")
	if err := CheckWriting(t.Context(), filepath.Dir(done), done); err != nil {
		t.Fatalf("a finished download: %v", err)
	}
	write("torrent/01.mkv")
	write("torrent/02.mkv.!qB")
	if err := CheckWriting(t.Context(), filepath.Join(dir, "torrent")); !errors.Is(err, ErrSourceDownloading) {
		t.Errorf("a folder with an unfinished torrent: %v", err)
	}
	alone := write("aria/01.mkv")
	write("aria/01.mkv.aria2")
	if err := CheckWriting(t.Context(), alone); !errors.Is(err, ErrSourceDownloading) {
		t.Errorf("a file aria2 is filling in: %v", err)
	}
	for _, name := range []string{"x.mkv.part", "Unconfirmed 1.crdownload", "x.MKV.XLTD", "x.zip.downloading"} {
		if !Downloading(name) {
			t.Errorf("%s not taken for a download", name)
		}
	}
	for _, name := range []string{"x.part1.rar", "part.mkv", "x.mkv"} {
		if Downloading(name) {
			t.Errorf("%s taken for a download", name)
		}
	}
}
