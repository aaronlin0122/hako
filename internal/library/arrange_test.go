package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronlin0122/hako/internal/db"
)

// TestArrange moves a library in the old layout and points the database at
// the new places; what clashes stays, and a second run finishes the rest.
func TestArrange(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "Library")
	write := func(rel string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(rel), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	exists := func(rel string) bool {
		_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
		return err == nil
	}
	write("anime/芙莉蓮 (2023)/Season 01/01.mkv")
	write("files/軟體/7-Zip/7z.exe")
	write("files/音樂/OST/01.flac")
	write("files/雜物.zip")
	write("音樂/OST/01.flac") // the owner's own folder, in the way
	// and one of the same name with other files: not merged, or deleting
	// the resource would take the owner's files with it.
	write("files/音樂/OST2/01.flac")
	write("音樂/OST2/bonus.flac")
	for _, q := range []string{
		`INSERT INTO users (id, username, display_name, password_hash, role, created_at) VALUES (1, 'a', 'A', 'x', 'admin', 0)`,
		`INSERT INTO resources (title, category, status, folder, created_by, created_at, updated_at)
			VALUES ('7-Zip', 'software', 'published', 'files/軟體/7-Zip', 1, 0, 0),
			       ('OST', 'music', 'published', 'files/音樂/OST', 1, 0, 0),
			       ('上傳中', 'other', 'draft', '.hako/uploads/3', 1, 0, 0)`,
		`INSERT INTO inbox_skipped (path, skipped_at) VALUES ('files/雜物.zip', 0), ('anime/舊', 0)`,
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	s := NewService(conn)
	if _, err := s.SetRoot(ctx, root); err != nil {
		t.Fatal(err)
	}
	folders := func() map[string]string {
		got := map[string]string{}
		rows, err := conn.Query(`SELECT title, folder FROM resources`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var title, folder string
			rows.Scan(&title, &folder)
			got[title] = folder
		}
		return got
	}
	if !exists("動漫/芙莉蓮 (2023)/Season 01/01.mkv") || !exists("軟體/7-Zip/7z.exe") || !exists("其他/雜物.zip") || exists("anime") {
		t.Fatal("not moved")
	}
	if !exists("files/音樂/OST/01.flac") || !exists("files/音樂/OST2/01.flac") || exists("音樂/OST2/01.flac") {
		t.Fatal("a clash was moved over")
	}
	if got := folders(); got["7-Zip"] != "軟體/7-Zip" || got["OST"] != "files/音樂/OST" || got["上傳中"] != ".hako/uploads/3" {
		t.Fatalf("folders after the first run: %v", got)
	}
	var skipped int
	conn.QueryRow(`SELECT COUNT(*) FROM inbox_skipped WHERE path IN ('其他/雜物.zip', 'anime/舊')`).Scan(&skipped)
	if skipped != 2 {
		t.Fatalf("skipped paths: %d of 2 as expected", skipped)
	}

	if !s.Pending(ctx) {
		t.Fatal("not pending with a clash left")
	}

	// The owner clears the way; the next start finishes.
	for _, dir := range []string{"OST", "OST2"} {
		if err := os.RemoveAll(filepath.Join(root, "音樂", dir)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Arrange(ctx); err != nil {
		t.Fatal(err)
	}
	if !exists("音樂/OST/01.flac") || exists("files") || folders()["OST"] != "音樂/OST" {
		t.Fatalf("second run: %v", folders())
	}

	// Once arranged, a folder the owner names anime is theirs; a database
	// restored from before is still pointed at the new places.
	write("anime/mine.txt")
	if s.Pending(ctx) {
		t.Fatal("pending once arranged")
	}
	if _, err := conn.Exec(`UPDATE resources SET folder = 'files/軟體/7-Zip' WHERE title = '7-Zip'`); err != nil {
		t.Fatal(err)
	}
	if err := s.Arrange(ctx); err != nil {
		t.Fatal(err)
	}
	if !exists("anime/mine.txt") || folders()["7-Zip"] != "軟體/7-Zip" {
		t.Fatalf("after arranging: %v", folders())
	}
}

func TestNewPlace(t *testing.T) {
	for from, want := range map[string]string{
		"anime/x":        "動漫/x",
		"anime":          "動漫",
		"files/軟體/7-Zip": "軟體/7-Zip",
		"files/雜物.zip":   "其他/雜物.zip",
		"files":          "files",
		".hako/trash/1":  ".hako/trash/1",
	} {
		if got := newPlace(from); got != want {
			t.Errorf("newPlace(%q) = %q, want %q", from, got, want)
		}
	}
}

// TestArrangeLeavesOtherFolders moves nothing out of a root that is not a
// library hako laid out the old way, such as a drive with a files folder.
func TestArrangeLeavesOtherFolders(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	root := t.TempDir()
	for _, rel := range []string{"files/report.docx", "anime/mine.txt"} {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := NewService(conn)
	if _, err := s.SetRoot(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"files/report.docx", "anime/mine.txt"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("%s moved: %v", rel, err)
		}
	}
	if s.Pending(context.Background()) {
		t.Fatal("pending for a root that is not hako's")
	}
}

// TestArrangeLaterFolders leaves anime and files folders the owner makes in
// a library that was never in the old layout, even after hako restarts.
func TestArrangeLaterFolders(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx := context.Background()
	root := t.TempDir()
	for _, q := range []string{
		`INSERT INTO users (id, username, display_name, password_hash, role, created_at) VALUES (1, 'a', 'A', 'x', 'admin', 0)`,
		`INSERT INTO works (id, title, folder, created_at, updated_at) VALUES (1, 'W', 'W', 0, 0)`,
		`INSERT INTO resources (title, category, status, folder, created_by, created_at, updated_at)
			VALUES ('7-Zip', 'software', 'published', '軟體/7-Zip', 1, 0, 0)`,
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, AnimeDir, "W"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := NewService(conn)
	if _, err := s.SetRoot(ctx, root); err != nil {
		t.Fatal(err)
	}
	rels := []string{"anime/mine.mkv", "files/taxes.pdf"}
	for _, rel := range rels {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if s.Pending(ctx) {
		t.Fatal("pending for a library that was never in the old layout")
	}
	if err := s.Arrange(ctx); err != nil {
		t.Fatal(err)
	}
	for _, rel := range rels {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("%s moved: %v", rel, err)
		}
	}
}
