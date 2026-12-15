package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestCopyTreeLeaves checks that a folder named to leave out is not copied,
// while one of that name deeper down is.
func TestCopyTreeLeaves(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "copy")
	for _, rel := range []string{"a.jpg", "thumbs/1/2.thumb", "x/thumbs/kept.jpg"} {
		p := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(rel), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyTree(context.Background(), src, dst, "thumbs"); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]bool{"a.jpg": true, "thumbs": false, "x/thumbs/kept.jpg": true} {
		_, err := os.Stat(filepath.Join(dst, filepath.FromSlash(rel)))
		if (err == nil) != want {
			t.Errorf("%s copied: %v, want %v", rel, err == nil, want)
		}
	}
}
