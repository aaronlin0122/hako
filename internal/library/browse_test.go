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

func TestCrumbs(t *testing.T) {
	dir := t.TempDir()
	deep := filepath.Join(dir, "動畫", "2024")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	l, err := Browse(deep)
	if err != nil {
		t.Fatal(err)
	}
	last := l.Crumbs[len(l.Crumbs)-1]
	if last.Name != "2024" || last.Path != deep {
		t.Fatalf("last crumb = %+v", last)
	}
	if up := l.Crumbs[len(l.Crumbs)-2]; up.Name != "動畫" || up.Path != filepath.Dir(deep) {
		t.Fatalf("crumb above = %+v", up)
	}
	if top := l.Crumbs[0]; filepath.Dir(top.Path) != top.Path || top.Name == "" {
		t.Fatalf("top crumb = %+v", top)
	}
}

func TestMakeFolder(t *testing.T) {
	dir := t.TempDir()
	made, err := MakeFolder(dir, " 新資料夾 ")
	if err != nil || made != filepath.Join(dir, "新資料夾") {
		t.Fatalf("made %q %v", made, err)
	}
	if info, err := os.Stat(made); err != nil || !info.IsDir() {
		t.Fatalf("not made: %v", err)
	}
	if _, err := MakeFolder(dir, "新資料夾"); !errors.Is(err, ErrFolderExists) {
		t.Fatalf("again: %v", err)
	}
	for _, bad := range []string{"", "..", "a/b", `a\b`, "a:b", "CON", "end."} {
		if _, err := MakeFolder(dir, bad); !errors.Is(err, ErrFolderName) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if _, err := MakeFolder(filepath.Join(dir, "missing"), "x"); !errors.Is(err, ErrFolderNotFound) {
		t.Fatalf("missing parent: %v", err)
	}
}
