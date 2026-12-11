package inbox

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/resources"
)

func write(t *testing.T, p string, body string, at time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

func TestList(t *testing.T) {
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	lib := library.NewService(conn)
	root := filepath.Join(dir, "lib")
	st, err := lib.SetRoot(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, display_name, password_hash, role, created_at) VALUES (1, 'aaron', 'Aaron', 'x', 'admin', 0)`,
		`INSERT INTO works (title, folder, created_at, updated_at) VALUES ('芙莉蓮', '葬送的芙莉蓮 (2023)', 0, 0)`,
		`INSERT INTO resources (title, category, status, folder, created_by, created_at, updated_at)
			VALUES ('工具', 'software', 'published', 'files/軟體/工具', 1, 0, 0)`,
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	// Making folders stamps them with the real time: "old" is now, and the
	// service's clock an hour on.
	now := time.Now().Add(time.Hour)
	old := now.Add(-time.Hour)
	write(t, filepath.Join(st.AnimeDir, "葬送的芙莉蓮 (2023)", "01.mkv"), "x", old) // a work
	write(t, filepath.Join(st.AnimeDir, "[Sub] 新番", "01.mkv"), "12345", old)
	write(t, filepath.Join(st.AnimeDir, "[Sub] 新番", ".part", "x"), "hidden", old)
	write(t, filepath.Join(st.AnimeDir, "單集.mp4"), "ab", now.Add(-10*time.Second)) // still copying
	write(t, filepath.Join(st.AnimeDir, ".tmp", "x"), "x", old)
	if err := os.MkdirAll(filepath.Join(st.AnimeDir, "空的"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(st.FilesDir, "軟體", "工具", "a.exe"), "x", old) // a resource
	write(t, filepath.Join(st.FilesDir, "電子書", "新書", "a.epub"), "abc", old.Add(time.Minute))
	write(t, filepath.Join(st.FilesDir, "雜物.zip"), "abcd", old.Add(-time.Minute))

	s := NewService(conn, lib)
	s.now = func() time.Time { return now }
	ctx := context.Background()
	list, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		path     string
		kind     Kind
		c        resources.Category
		files    int
		size     int64
		settling bool
	}
	want := []row{
		{"anime/單集.mp4", Anime, "", 1, 2, true},
		{"files/電子書/新書", Resource, resources.Book, 1, 3, false},
		{"anime/[Sub] 新番", Anime, "", 1, 5, false},
		{"files/雜物.zip", Resource, "", 1, 4, false},
	}
	if len(list) != len(want) {
		t.Fatalf("got %d entries: %+v", len(list), list)
	}
	for i, w := range want {
		e := list[i]
		got := row{e.Path, e.Kind, e.Category, e.Files, e.Size, e.Settling}
		if got != w {
			t.Errorf("entry %d: got %+v, want %+v", i, got, w)
		}
	}
	if list[2].Source != filepath.Join(st.AnimeDir, "[Sub] 新番") || !list[2].IsDir {
		t.Errorf("source: %+v", list[2])
	}

	if err := s.Skip(ctx, "anime/nothing", true); !errors.Is(err, ErrNotListed) {
		t.Fatalf("skip unknown: %v", err)
	}
	if err := s.Skip(ctx, "FILES/雜物.zip", true); err != nil {
		t.Fatal(err)
	}
	list, _ = s.List(ctx)
	if !list[3].Skipped || list[0].Skipped {
		t.Fatalf("skipped: %+v", list)
	}
	if err := s.Skip(ctx, "files/雜物.zip", false); err != nil {
		t.Fatal(err)
	}
	list, _ = s.List(ctx)
	if list[3].Skipped {
		t.Fatal("still skipped")
	}

	// A skipped entry that is gone is forgotten, so a new one of that name shows.
	if err := s.Skip(ctx, "files/雜物.zip", true); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(st.FilesDir, "雜物.zip")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.List(ctx); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(st.FilesDir, "雜物.zip"), "new", old)
	list, _ = s.List(ctx)
	for _, e := range list {
		if e.Path == "files/雜物.zip" && e.Skipped {
			t.Fatal("new file came back skipped")
		}
	}
}
