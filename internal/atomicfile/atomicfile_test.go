package atomicfile

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "file")
	var wg sync.WaitGroup
	for _, s := range []string{"one", "two", "three", "four"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Renames over a file another writer just put there may fail on
			// Windows; here only a torn or missing file is wrong.
			_ = Write(path, []byte(s))
		}()
	}
	wg.Wait()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	switch string(got) {
	case "one", "two", "three", "four":
	default:
		t.Errorf("content = %q", got)
	}
	left, _ := os.ReadDir(filepath.Dir(path))
	if len(left) != 1 {
		t.Errorf("%d files left, want 1", len(left))
	}
}

func TestWriteStamped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "thumb")
	mod := time.Date(2024, 5, 1, 12, 0, 0, 0, time.UTC)
	if err := WriteStamped(path, []byte("x"), mod); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || !fi.ModTime().Equal(mod) {
		t.Fatalf("modified %v, want %v (%v)", fi.ModTime(), mod, err)
	}
}

func TestSwapDir(t *testing.T) {
	base := t.TempDir()
	dir, tmp := filepath.Join(base, "view"), filepath.Join(base, "view.new")
	write := func(folder, content string) {
		t.Helper()
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, "p"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, "p"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	write(tmp, "first")
	if err := SwapDir(tmp, dir); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != "first" {
		t.Errorf("got %q, want first", got)
	}
	write(tmp, "second")
	if err := SwapDir(tmp, dir); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != "second" {
		t.Errorf("got %q, want second", got)
	}
	// A new folder that is not there leaves the old one whole.
	if err := SwapDir(tmp, dir); err == nil {
		t.Error("swapped in a missing folder")
	}
	if got := read(); got != "second" {
		t.Errorf("got %q after a failed swap, want second", got)
	}
	entries, _ := os.ReadDir(base)
	if len(entries) != 1 {
		t.Errorf("left %d entries, want only the folder", len(entries))
	}
}
