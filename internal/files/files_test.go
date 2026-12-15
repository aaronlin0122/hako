package files

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/aaronlin0122/hako/internal/anime"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/manga"
	"github.com/aaronlin0122/hako/internal/resources"
	"github.com/aaronlin0122/hako/internal/secret"
	"github.com/aaronlin0122/hako/internal/share"
)

type fixture struct {
	s     *Service
	res   *resources.Service
	jobs  *jobs.Runner
	root  string
	admin *auth.User
}

func setup(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := conn.Exec(`INSERT INTO users (id, username, display_name, password_hash, role, created_at)
		VALUES (1, 'aaron', 'Aaron', 'x', 'admin', 0)`); err != nil {
		t.Fatal(err)
	}
	lib := library.NewService(conn)
	root := filepath.Join(dir, "lib")
	if _, err := lib.SetRoot(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	box, err := secret.OpenBox(dir)
	if err != nil {
		t.Fatal(err)
	}
	runner := jobs.New(conn)
	res := resources.NewService(conn, resources.Options{Library: lib, Jobs: runner,
		Shares: share.NewService(conn, box), CoverDir: filepath.Join(dir, "covers")})
	animeSvc := anime.NewService(conn, anime.Options{Library: lib, Jobs: runner,
		PosterDir: filepath.Join(dir, "posters"), BackdropDir: filepath.Join(dir, "backdrops"), MediaDir: filepath.Join(dir, "media")})
	mangaSvc := manga.NewService(conn, manga.Options{Library: lib, Jobs: runner,
		CoverDir: filepath.Join(dir, "manga-covers"), OldViewDir: filepath.Join(dir, "views")})
	return &fixture{s: NewService(conn, Options{Library: lib, Resources: res, Anime: animeSvc, Manga: mangaSvc, Jobs: runner}),
		res: res, jobs: runner, root: root,
		admin: &auth.User{ID: 1, Role: auth.RoleAdmin}}
}

func (f *fixture) write(t *testing.T, rel, body string) {
	t.Helper()
	p := abs(f.root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) has(rel string) bool { return exists(abs(f.root, rel)) }

func names(l *Listing) []string {
	var out []string
	for _, e := range l.Entries {
		out = append(out, e.Name)
	}
	return out
}

func TestListMakeRenameMove(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.write(t, "雜物/b.txt", "b")
	f.write(t, "a.txt", "a")
	f.write(t, "好友/mika/上傳/c.txt", "c")
	l, err := f.s.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	// Folders first, hako's own .hako left out, the category folders and
	// 好友 locked.
	if got := names(l); len(got) != len(library.Folders)+3 || got[len(got)-1] != "a.txt" {
		t.Fatalf("root: %v", got)
	}
	for _, e := range l.Entries {
		if e.Locked != (e.Name != "雜物" && e.Name != "a.txt") {
			t.Errorf("%s locked = %v", e.Name, e.Locked)
		}
	}
	// So is each friend's folder, their uploads' home; what is in it is not.
	for rel, locked := range map[string]bool{"好友": true, "好友/mika": false} {
		l, err := f.s.List(ctx, rel)
		if err != nil || len(l.Entries) != 1 || l.Entries[0].Locked != locked {
			t.Errorf("%s: %+v %v", rel, l, err)
		}
	}
	for _, bad := range []string{"..", ".hako", "雜物/../..", `a\b`, "c:x"} {
		if _, err := f.s.List(ctx, bad); !errors.Is(err, ErrNotFound) {
			t.Errorf("list %q: %v", bad, err)
		}
	}
	if _, err := f.s.MakeFolder(ctx, "雜物", "新"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.MakeFolder(ctx, "雜物", "新"); !errors.Is(err, ErrNameTaken) {
		t.Errorf("same folder again: %v", err)
	}
	if _, err := f.s.MakeFolder(ctx, "雜物", "a/b"); !errors.Is(err, library.ErrFolderName) {
		t.Errorf("name with a slash: %v", err)
	}
	if _, err := f.s.Rename(ctx, "動漫", "x"); !errors.Is(err, ErrLocked) {
		t.Errorf("rename a category folder: %v", err)
	}
	if to, err := f.s.Rename(ctx, "雜物", "收納"); err != nil || to != "收納" || !f.has("收納/b.txt") {
		t.Fatalf("rename: %q %v", to, err)
	}
	if _, err := f.s.Rename(ctx, "a.txt", "收納"); !errors.Is(err, ErrNameTaken) {
		t.Errorf("rename onto another: %v", err)
	}
	if _, err := f.s.Move(ctx, []string{"收納"}, "收納/新"); !errors.Is(err, ErrIntoItself) {
		t.Errorf("move into itself: %v", err)
	}
	moved, err := f.s.Move(ctx, []string{"a.txt"}, "收納/新")
	if err != nil || len(moved) != 1 || moved[0] != "收納/新/a.txt" || !f.has("收納/新/a.txt") {
		t.Fatalf("move: %v %v", moved, err)
	}
}

// A resource's folder renamed, moved or held by a folder that moves keeps
// its resource; its own files stay its to change.
func TestResourcesFollow(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.write(t, "收納/工具/setup.exe", "MZ")
	id, err := f.s.Tag(ctx, "收納/工具", General, f.admin)
	if err != nil {
		t.Fatal(err)
	}
	r, err := f.res.Get(ctx, f.admin, id)
	if err != nil || r.Title != "工具" || r.FileCount != 1 || r.Category != resources.Other {
		t.Fatalf("tagged: %+v %v", r, err)
	}
	if _, err := f.s.Tag(ctx, "收納", General, f.admin); !errors.Is(err, resources.ErrHoldsTagged) {
		t.Errorf("tag what holds a resource: %v", err)
	}
	l, err := f.s.List(ctx, "收納")
	if err != nil || len(l.Entries) != 1 || l.Entries[0].Tag != General || l.Entries[0].ItemID != id || l.Entries[0].Locked {
		t.Fatalf("listed: %+v %v", l, err)
	}
	if l, err := f.s.List(ctx, "收納/工具"); err != nil || l.Inside == nil || !l.Closed || !l.Entries[0].Locked {
		t.Fatalf("inside: %+v %v", l, err)
	}
	if _, err := f.s.MakeFolder(ctx, "收納/工具", "x"); !errors.Is(err, ErrLocked) {
		t.Errorf("folder made in a resource: %v", err)
	}
	if _, err := f.s.Rename(ctx, "收納/工具", "軟體集"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Rename(ctx, "收納", "倉庫"); err != nil {
		t.Fatal(err)
	}
	path, _, err := f.res.FilePath(ctx, mustGet(t, f, id), firstFile(t, f, id))
	if err != nil || path != abs(f.root, "倉庫/軟體集/setup.exe") {
		t.Fatalf("file after the moves: %q %v", path, err)
	}
	if err := f.s.Untag(ctx, "倉庫/軟體集"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.res.Get(ctx, f.admin, id); !errors.Is(err, resources.ErrNotFound) || !f.has("倉庫/軟體集/setup.exe") {
		t.Fatalf("untagged: %v", err)
	}
	if err := f.s.Untag(ctx, "倉庫/軟體集"); !errors.Is(err, ErrNotTagged) {
		t.Errorf("untag again: %v", err)
	}
}

func mustGet(t *testing.T, f *fixture, id int64) *resources.Resource {
	t.Helper()
	r, err := f.res.Get(context.Background(), f.admin, id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func firstFile(t *testing.T, f *fixture, id int64) int64 {
	t.Helper()
	r := mustGet(t, f, id)
	if len(r.Files) == 0 {
		t.Fatal("no files")
	}
	return r.Files[0].ID
}

func TestTrashRestorePurge(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.write(t, "收納/工具/setup.exe", "MZ")
	f.write(t, "舊.txt", "old")
	id, err := f.s.Tag(ctx, "收納/工具", General, f.admin)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.Trash(ctx, []string{"收納", "舊.txt"}, f.admin.ID); err != nil {
		t.Fatal(err)
	}
	if f.has("收納") || f.has("舊.txt") {
		t.Fatal("still there")
	}
	// The resource in it went with it.
	if _, err := f.res.Get(ctx, f.admin, id); !errors.Is(err, resources.ErrNotFound) {
		t.Errorf("resource in a trashed folder: %v", err)
	}
	list, err := f.s.ListTrash(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("trash: %+v %v", list, err)
	}
	var folder, file Trashed
	for _, t := range list {
		if t.Dir {
			folder = t
		} else {
			file = t
		}
	}
	if folder.Name != "收納" || folder.Size != 2 || folder.Original != "收納" ||
		!folder.GoneAt.Equal(folder.DeletedAt.Add(resources.TrashKept)) {
		t.Errorf("folder in the trash: %+v", folder)
	}
	f.write(t, "舊.txt", "new")
	if _, err := f.s.Restore(ctx, file.ID); !errors.Is(err, ErrRestoreTo) {
		t.Errorf("restore onto another: %v", err)
	}
	if to, err := f.s.Restore(ctx, folder.ID); err != nil || to != "收納" || !f.has("收納/工具/setup.exe") {
		t.Fatalf("restore: %q %v", to, err)
	}
	if err := f.s.Purge(ctx, file.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := f.s.ListTrash(ctx); err != nil || len(list) != 0 {
		t.Fatalf("trash after: %+v %v", list, err)
	}
	trash, _ := os.ReadDir(abs(f.root, library.TrashDir))
	if len(trash) != 0 {
		t.Errorf("left in the trash folder: %v", trash)
	}
	if err := f.s.Trash(ctx, []string{"漫畫"}, f.admin.ID); !errors.Is(err, ErrLocked) {
		t.Errorf("trash a category folder: %v", err)
	}
}

// What an import is placing files from stays where it is meanwhile.
func TestBusyWithImport(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.write(t, "收納/工具/setup.exe", "MZ")
	if _, err := f.jobs.Enqueue(ctx, "resource.import", "x", map[string]string{"source": abs(f.root, "收納/工具")}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Rename(ctx, "收納", "x"); !errors.Is(err, jobs.ErrImporting) {
		t.Errorf("rename what holds a source: %v", err)
	}
	if err := f.s.Trash(ctx, []string{"收納/工具/setup.exe"}, 1); !errors.Is(err, jobs.ErrImporting) {
		t.Errorf("trash what is in a source: %v", err)
	}
}

func TestOpen(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.write(t, "a/b.txt", "b")
	if p, err := f.s.Open(ctx, "a/b.txt"); err != nil || p != abs(f.root, "a/b.txt") {
		t.Fatalf("open: %q %v", p, err)
	}
	for _, bad := range []string{"a", "", ".hako/trash", "a/c.txt"} {
		if _, err := f.s.Open(ctx, bad); !errors.Is(err, ErrNotFound) {
			t.Errorf("open %q: %v", bad, err)
		}
	}
}

// A work's folder, what is in it and what holds it stay where they are
// until anime moves to the new layout.
func TestWorksFollow(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.write(t, "動漫/芙莉蓮/Season 01/01.mkv", "v")
	f.write(t, "動漫/芙莉蓮/Season 01/01.ass", "s")
	f.write(t, "動漫/芙莉蓮外傳/01.mkv", "v") // a name that starts the same
	f.write(t, "漫畫/Nana/01.cbz", "z")
	f.write(t, "動漫/待整理/01.mkv", "v")
	for _, q := range []string{
		`INSERT INTO works (id, title, folder, created_at, updated_at) VALUES (7, '芙莉蓮', '動漫/芙莉蓮', 0, 0)`,
		`INSERT INTO works (id, title, folder, created_at, updated_at) VALUES (8, '外傳', '動漫/芙莉蓮外傳', 0, 0)`,
		`INSERT INTO episodes (id, work_id, number, path) VALUES (70, 7, 1, '動漫/芙莉蓮/Season 01/01.mkv')`,
		`INSERT INTO episodes (id, work_id, number, path) VALUES (71, 7, 2, NULL)`,
		`INSERT INTO episodes (id, work_id, number, path) VALUES (80, 8, 1, '動漫/芙莉蓮外傳/01.mkv')`,
		`INSERT INTO episode_subtitles (episode_id, position, path) VALUES (70, 0, '動漫/芙莉蓮/Season 01/01.ass')`,
		`INSERT INTO watch_progress (user_id, episode_id, position_seconds, duration_seconds, updated_at) VALUES (1, 70, 60, 1400, 0)`,
		`INSERT INTO manga (id, title, folder, created_at, updated_at) VALUES (9, 'Nana', '漫畫/Nana', 0, 0)`,
		`INSERT INTO manga_volumes (id, manga_id, name, path, format, size_bytes, storage, added_at)
			VALUES (90, 9, '01', '漫畫/Nana/01.cbz', 'zip', 1, 'move', 0)`,
	} {
		if _, err := f.s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	paths := func() []string {
		t.Helper()
		var out []string
		for _, c := range keptPaths {
			rows, err := f.s.db.Query(`SELECT ` + c.column + ` FROM ` + c.table + ` WHERE ` + c.column + ` IS NOT NULL ORDER BY 1`)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var p string
				if err := rows.Scan(&p); err != nil {
					t.Fatal(err)
				}
				out = append(out, p)
			}
			rows.Close()
		}
		return out
	}
	want := func(what string, w ...string) {
		t.Helper()
		if got := paths(); !slices.Equal(got, w) {
			t.Fatalf("%s:\n got %q\nwant %q", what, got, w)
		}
		for _, p := range w {
			if !f.has(p) {
				t.Fatalf("%s: %s not on disk", what, p)
			}
		}
	}

	l, err := f.s.List(ctx, "動漫")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range l.Entries {
		if e.Locked || e.Name == "芙莉蓮" && (e.Tag != Anime || e.ItemID != 7) {
			t.Errorf("%+v", e)
		}
	}
	// What is in a work is the work's to change, and nothing goes in.
	if _, err := f.s.Rename(ctx, "動漫/芙莉蓮/Season 01/01.mkv", "x.mkv"); !errors.Is(err, ErrLocked) {
		t.Errorf("rename in a work: %v", err)
	}
	if _, err := f.s.Move(ctx, []string{"動漫/待整理/01.mkv"}, "動漫/芙莉蓮"); !errors.Is(err, ErrLocked) {
		t.Errorf("move into a work: %v", err)
	}
	if _, err := f.s.Tag(ctx, "動漫/芙莉蓮", General, f.admin); !errors.Is(err, resources.ErrTagged) {
		t.Errorf("tag a work: %v", err)
	}
	if _, err := f.s.Tag(ctx, "動漫", General, f.admin); !errors.Is(err, ErrLocked) {
		t.Errorf("tag the anime folder: %v", err)
	}

	// Renamed, the work's paths follow; the work beside it keeps its own.
	if _, err := f.s.Rename(ctx, "動漫/芙莉蓮", "葬送的芙莉蓮"); err != nil {
		t.Fatal(err)
	}
	want("rename",
		"動漫/芙莉蓮外傳", "動漫/葬送的芙莉蓮",
		"動漫/芙莉蓮外傳/01.mkv", "動漫/葬送的芙莉蓮/Season 01/01.mkv",
		"動漫/葬送的芙莉蓮/Season 01/01.ass",
		"漫畫/Nana", "漫畫/Nana/01.cbz")

	// A folder holding works and series moves them all.
	if _, err := f.s.MakeFolder(ctx, "", "收藏"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Move(ctx, []string{"動漫/葬送的芙莉蓮", "漫畫/Nana"}, "收藏"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Rename(ctx, "收藏", "最愛"); err != nil {
		t.Fatal(err)
	}
	want("move",
		"動漫/芙莉蓮外傳", "最愛/葬送的芙莉蓮",
		"動漫/芙莉蓮外傳/01.mkv", "最愛/葬送的芙莉蓮/Season 01/01.mkv",
		"最愛/葬送的芙莉蓮/Season 01/01.ass",
		"最愛/Nana", "最愛/Nana/01.cbz")
	l, err = f.s.List(ctx, "最愛")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Entries) != 2 || l.Entries[0].Tag != Manga || l.Entries[1].Tag != Anime {
		t.Errorf("tags moved with the folders: %+v", l.Entries)
	}
	if l.Entries[0].Holds || l.Entries[1].Holds {
		t.Errorf("an item does not hold itself: %+v", l.Entries)
	}
	if l, err = f.s.List(ctx, ""); err != nil {
		t.Fatal(err)
	}
	for _, e := range l.Entries {
		if holds := e.Name == "最愛" || e.Name == "動漫"; e.Holds != holds {
			t.Errorf("holds: %+v", e)
		}
	}

	// Not while an import still places files into a work in it.
	if _, err := f.jobs.Enqueue(ctx, "anime.import", "", map[string]any{"workId": 7}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Rename(ctx, "最愛", "x"); !errors.Is(err, jobs.ErrImporting) {
		t.Errorf("rename while importing: %v", err)
	}
	if err := f.s.Trash(ctx, []string{"最愛"}, 1); !errors.Is(err, jobs.ErrImporting) {
		t.Errorf("trash while importing: %v", err)
	}
	if _, err := f.s.db.Exec(`UPDATE jobs SET status = 'done'`); err != nil {
		t.Fatal(err)
	}

	// In the trash, the work and series are forgotten with their progress;
	// back from it, the folder is a plain one.
	if err := f.s.Trash(ctx, []string{"最愛"}, 1); err != nil {
		t.Fatal(err)
	}
	want("trash", "動漫/芙莉蓮外傳", "動漫/芙莉蓮外傳/01.mkv")
	var progress int
	if err := f.s.db.QueryRow(`SELECT count(*) FROM watch_progress`).Scan(&progress); err != nil || progress != 0 {
		t.Errorf("progress = %d, %v", progress, err)
	}
	trash, err := f.s.ListTrash(ctx)
	if err != nil || len(trash) != 1 {
		t.Fatalf("trash = %+v, %v", trash, err)
	}
	if _, err := f.s.Restore(ctx, trash[0].ID); err != nil {
		t.Fatal(err)
	}
	if l, err = f.s.List(ctx, "最愛"); err != nil || len(l.Entries) != 2 || l.Entries[0].Tag != "" || l.Entries[1].Tag != "" {
		t.Errorf("restored: %+v, %v", l, err)
	}
}

func TestTagChecksTheFolder(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.write(t, "收藏/芙莉蓮/01.mkv", "v")
	if _, err := f.s.db.Exec(`INSERT INTO works (id, title, folder, created_at, updated_at) VALUES (7, '芙莉蓮', '收藏/芙莉蓮', 0, 0)`); err != nil {
		t.Fatal(err)
	}
	f.write(t, "a.mkv", "v")
	req := anime.ImportRequest{SubjectID: 1, Items: []anime.ImportItem{{Source: "x", Number: 1}}}
	for rel, want := range map[string]error{
		"動漫":            ErrLocked,
		"收藏":            resources.ErrHoldsTagged,
		"收藏/芙莉蓮":        resources.ErrTagged,
		"收藏/芙莉蓮/01.mkv": ErrLocked,
		"a.mkv":         ErrNotFound,
		"沒有":            ErrNotFound,
		"../外面":         ErrNotFound,
	} {
		if _, _, err := f.s.TagAnime(ctx, rel, req); !errors.Is(err, want) {
			t.Errorf("tag %s: %v, want %v", rel, err, want)
		}
		if _, err := f.s.PreviewAnime(ctx, rel, 1, ""); !errors.Is(err, want) {
			t.Errorf("preview %s: %v, want %v", rel, err, want)
		}
		if _, _, err := f.s.TagManga(ctx, rel, manga.ImportRequest{Title: "x", Items: []manga.ImportItem{{Source: "x"}}}); !errors.Is(err, want) {
			t.Errorf("tag manga %s: %v, want %v", rel, err, want)
		}
		if _, err := f.s.PreviewManga(ctx, rel, 0, "x"); !errors.Is(err, want) {
			t.Errorf("preview manga %s: %v, want %v", rel, err, want)
		}
	}
}
