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

	root := filepath.Join(t.TempDir(), "Library")
	st, err = s.SetRoot(ctx, root+string(filepath.Separator))
	if err != nil {
		t.Fatal(err)
	}
	if !st.Configured || st.Root != root || st.FreeBytes == 0 {
		t.Fatalf("status = %+v", st)
	}
	for _, d := range []string{st.AnimeDir, st.FilesDir} {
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
