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
