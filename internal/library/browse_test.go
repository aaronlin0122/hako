package library

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestBrowse(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"b-folder", "A-folder", ".hidden", "$RECYCLE.BIN"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, size := range map[string]int{"z.mkv": 3, "a.txt": 1, ".DS_Store": 1} {
		if err := os.WriteFile(filepath.Join(dir, name), make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	l, err := Browse(dir + string(filepath.Separator) + ".")
	if err != nil {
		t.Fatal(err)
	}
	if l.Path != dir || l.Parent != filepath.Dir(dir) {
		t.Errorf("path %q parent %q", l.Path, l.Parent)
	}
	var got []string
	for _, e := range l.Entries {
		got = append(got, e.Name)
	}
	want := []string{"A-folder", "b-folder", "a.txt", "z.mkv"}
	if len(got) != len(want) {
		t.Fatalf("entries %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("entries %v, want %v", got, want)
		}
	}
	if e := l.Entries[3]; e.Dir || e.Size != 3 || e.Path != filepath.Join(dir, "z.mkv") {
		t.Errorf("file entry %+v", e)
	}

	for _, bad := range []string{"relative", filepath.Join(dir, "missing"), filepath.Join(dir, "z.mkv")} {
		if _, err := Browse(bad); !errors.Is(err, ErrFolderNotFound) {
			t.Errorf("Browse(%q) = %v", bad, err)
		}
	}
	if top, err := Browse(string(filepath.Separator)); err != nil || top.Parent != "" {
		t.Errorf("root: %+v %v", top, err)
	}
}
