package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronlin0122/hako/internal/db"
)

func TestSetRoot(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	s := NewService(conn)
	ctx := context.Background()

	st, err := s.Status(ctx)
	if err != nil || st.Configured {
		t.Fatalf("fresh status = %+v, %v", st, err)
	}
	if _, err := s.SetRoot(ctx, "relative/path"); !errors.Is(err, ErrRootNotAbsolute) {
		t.Fatalf("relative root: %v", err)
	}
	// Under a file, as under a drive that is not there, no folder can be made.
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetRoot(ctx, filepath.Join(file, "Library")); !errors.Is(err, ErrRootUnwritable) {
		t.Fatalf("root under a file: %v", err)
	}

	root := filepath.Join(t.TempDir(), "Library")
	st, err = s.SetRoot(ctx, root+string(filepath.Separator))
	if err != nil {
		t.Fatal(err)
	}
	if !st.Configured || st.Root != root || st.FreeBytes == 0 {
		t.Fatalf("status = %+v", st)
	}
	for _, name := range Folders {
		d := st.Dir(name)
		if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
			t.Errorf("%s not created: %v", d, err)
		}
	}

	// Changing the root again overwrites the setting.
	root2 := filepath.Join(t.TempDir(), "Other")
	if st, err = s.SetRoot(ctx, root2); err != nil || st.Root != root2 {
		t.Fatalf("second SetRoot = %+v, %v", st, err)
	}
}

func TestCheckSource(t *testing.T) {
	root := t.TempDir()
	st := Status{Configured: true, Root: root, AnimeDir: filepath.Join(root, AnimeDir)}
	dirs := []string{st.Dir(SoftwareDir), st.Dir(OtherDir)}
	taken := []string{"軟體/工具"}
	// Another name for the library, and a folder reaching what holds it.
	alias := filepath.Join(t.TempDir(), "alias")
	holder := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "軟體", "新的"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(root), filepath.Join(holder, "lib")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		source    string
		inLibrary bool
		err       error
	}{
		{filepath.Join(filepath.Dir(root), "elsewhere"), false, nil},
		{filepath.Join(root, "軟體", "新的"), true, nil},
		{filepath.Join(root, "其他", "雜物.zip"), true, nil},
		{filepath.Join(root, "軟體"), true, ErrSourceIsLibrary},            // holds a resource
		{filepath.Join(root, "軟體", "工具", "a"), true, ErrSourceIsLibrary}, // inside one
		{filepath.Join(root, "其他"), true, ErrSourceIsLibrary},
		{filepath.Join(root, "動漫", "新番"), true, ErrSourceIsLibrary}, // the other import's folder
		{filepath.Join(root, "雜物"), true, ErrSourceIsLibrary},       // loose at the root
		{root, true, ErrSourceIsLibrary},
		{filepath.Join(root, ".hako", "trash"), true, ErrSourceIsLibrary},
		{filepath.Dir(root), false, ErrSourceHoldsLibrary},           // the library is inside
		{filepath.Join(alias, "軟體", "新的"), true, ErrSourceIsLibrary}, // the library by another name
		{filepath.Join(holder, "lib"), false, ErrSourceHoldsLibrary},
	} {
		in, err := st.CheckSource(c.source, dirs, taken)
		if in != c.inLibrary || !errors.Is(err, c.err) {
			t.Errorf("%s: got %v %v", c.source, in, err)
		}
	}
}
