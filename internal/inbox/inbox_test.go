package inbox

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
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
		`INSERT INTO works (title, folder, created_at, updated_at) VALUES ('芙莉蓮', '動漫/葬送的芙莉蓮 (2023)', 0, 0)`,
		`INSERT INTO manga (title, folder, created_at, updated_at) VALUES ('芙莉蓮', '漫畫/葬送的芙莉蓮 (2020)', 0, 0)`,
		`INSERT INTO resources (title, category, status, folder, created_by, created_at, updated_at)
			VALUES ('工具', 'software', 'published', '軟體/工具', 1, 0, 0)`,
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
	write(t, filepath.Join(st.AnimeDir, "desktop.ini"), "[.ShellClassInfo]", old)
	write(t, filepath.Join(st.Root, "軟體", "整理過", "Thumbs.db"), "x", old) // left by Explorer
	if err := os.MkdirAll(filepath.Join(st.AnimeDir, "空的"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(st.Root, "軟體", "工具", "a.exe"), "x", old) // a resource
	write(t, filepath.Join(st.Root, "電子書", "新書", "a.epub"), "abc", old.Add(time.Minute))
	write(t, filepath.Join(st.Root, "其他", "雜物.zip"), "abcd", old.Add(-time.Minute))
	write(t, filepath.Join(st.Root, "漫畫", "葬送的芙莉蓮 (2020)", "v1.cbz"), "x", old) // a series
	write(t, filepath.Join(st.Root, "漫畫", "新漫畫 第01卷.7z"), "abcdef", old.Add(-2*time.Minute))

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
		{"動漫/單集.mp4", Anime, "", 1, 2, true},
		{"電子書/新書", Resource, resources.Book, 1, 3, false},
		{"動漫/[Sub] 新番", Anime, "", 1, 5, false},
		{"其他/雜物.zip", Resource, resources.Other, 1, 4, false},
		{"漫畫/新漫畫 第01卷.7z", Manga, "", 1, 6, false},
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

	if err := s.Skip(ctx, "動漫/nothing", true); !errors.Is(err, ErrNotListed) {
		t.Fatalf("skip unknown: %v", err)
	}
	if err := s.Skip(ctx, "其他/雜物.ZIP", true); err != nil {
		t.Fatal(err)
	}
	list, _ = s.List(ctx)
	if !list[3].Skipped || list[0].Skipped {
		t.Fatalf("skipped: %+v", list)
	}
	// With the library's drive away, nothing is listed and the skip stays.
	away := st.Root + "-away"
	if err := os.Rename(st.Root, away); err != nil {
		t.Fatal(err)
	}
	if list, err := s.List(ctx); err != nil || len(list) != 0 {
		t.Fatalf("drive away: %+v %v", list, err)
	}
	if err := os.Rename(away, st.Root); err != nil {
		t.Fatal(err)
	}
	list, _ = s.List(ctx)
	if !list[3].Skipped {
		t.Fatal("skip forgotten while the drive was away")
	}
	if err := s.Skip(ctx, "其他/雜物.zip", false); err != nil {
		t.Fatal(err)
	}
	list, _ = s.List(ctx)
	if list[3].Skipped {
		t.Fatal("still skipped")
	}

	// Dated ahead of the clock: no copy is going on.
	write(t, filepath.Join(st.Root, "其他", "未來.zip"), "x", now.Add(24*time.Hour))
	list, _ = s.List(ctx)
	for _, e := range list {
		if e.Path == "其他/未來.zip" && e.Settling {
			t.Error("a file dated ahead stays settling")
		}
	}

	// A skipped entry that is gone is forgotten, so a new one of that name shows.
	if err := s.Skip(ctx, "其他/雜物.zip", true); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(st.Root, "其他", "雜物.zip")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.List(ctx); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(st.Root, "其他", "雜物.zip"), "new", old)
	list, _ = s.List(ctx)
	for _, e := range list {
		if e.Path == "其他/雜物.zip" && e.Skipped {
			t.Fatal("new file came back skipped")
		}
	}
}

// A folder of very many files is read only so far.
func TestListStopsInAHugeFolder(t *testing.T) {
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	lib := library.NewService(conn)
	st, err := lib.SetRoot(context.Background(), filepath.Join(dir, "lib"))
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(st.Root, "其他", "圖片")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range walkLimit + 10 {
		if err := os.WriteFile(filepath.Join(folder, fmt.Sprintf("%05d.jpg", i)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	list, err := NewService(conn, lib).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || !list[0].More || list[0].Files != walkLimit {
		t.Fatalf("list = %+v", list)
	}

	// Long since put there, but for a folder past the limit still being
	// filled: its own time shows it.
	old := time.Now().Add(-time.Hour)
	later := filepath.Join(folder, "zz")
	write(t, filepath.Join(later, "a.jpg"), "x", old)
	for _, p := range []string{folder, filepath.Dir(folder)} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	_ = filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			err = os.Chtimes(p, old, old)
		}
		return err
	})
	list, err = NewService(conn, lib).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || !list[0].Settling {
		t.Fatalf("a folder being filled past the limit is not settling: %+v", list)
	}
	if err := os.Chtimes(later, old, old); err != nil {
		t.Fatal(err)
	}
	if list, _ = NewService(conn, lib).List(context.Background()); len(list) != 1 || list[0].Settling {
		t.Fatalf("settled folder: %+v", list)
	}
}
