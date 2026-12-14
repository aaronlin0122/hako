package resources

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/place"
)

// A copy a crash cut short goes after a day; one being written stays.
func TestRemoveParts(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "動漫", "a.mkv"+place.PartSuffix)
	fresh := filepath.Join(root, "軟體", "b.zip"+place.PartSuffix)
	for _, p := range []string{old, fresh} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-2 * partTTL)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	if err := removeParts(root, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("old part kept: %v", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("fresh part removed: %v", err)
	}
}
