package resources

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/place"
	"github.com/aaronlin0122/hako/internal/secret"
	"github.com/aaronlin0122/hako/internal/share"
)

type fixture struct {
	s      *Service
	shares *share.Service
	jobs   *jobs.Runner
	root   string
	now    *time.Time
	admin  *auth.User
	friend *auth.User
	viewer *auth.User
}

func setup(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	for _, q := range []string{
		`INSERT INTO users (id, username, display_name, password_hash, role, created_at) VALUES (1, 'aaron', 'Aaron', 'x', 'admin', 0)`,
		// Friends may do nothing but what their roles grant: Ben may upload 10 bytes.
		`UPDATE roles SET anime_access = 0, manga_access = 0, resources_access = 0 WHERE base`,
		`INSERT INTO users (id, username, display_name, password_hash, role, created_at) VALUES (2, 'ben', 'Ben', 'x', 'friend', 0)`,
		`INSERT INTO roles (id, name, can_upload, upload_quota_bytes, created_at) VALUES (10, 'upload', 1, 10, 0)`,
		`INSERT INTO user_roles (user_id, role_id) VALUES (2, 10)`,
		`INSERT INTO users (id, username, display_name, password_hash, role, created_at) VALUES (3, 'cat', 'Cat', 'x', 'friend', 0)`,
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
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
	f := &fixture{shares: share.NewService(conn, box), jobs: jobs.New(conn), root: root,
		admin: &auth.User{ID: 1, Role: auth.RoleAdmin},
		friend: &auth.User{ID: 2, Username: "mika", Role: auth.RoleFriend, Permissions: auth.Permissions{
			Resources: auth.AccessDownload, CanUpload: true, UploadQuotaBytes: 10}},
		viewer: &auth.User{ID: 3, Role: auth.RoleFriend, Permissions: auth.Permissions{Resources: auth.AccessView}}}
	f.s = NewService(conn, Options{Library: lib, Jobs: f.jobs, Shares: f.shares, CoverDir: filepath.Join(dir, "covers")})
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	f.now = &now
	f.s.now = func() time.Time { return *f.now }
	return f
}

// send uploads body in one piece.
func (f *fixture) send(u *auth.User, id int64, name, body string) (*Upload, error) {
	ctx := context.Background()
	up, err := f.s.StartUpload(ctx, u, id, name, int64(len(body)), "")
	if err != nil || up.File != nil {
		return up, err
	}
	return f.s.WriteChunk(ctx, u, id, up.ID, 0, int64(len(body)), strings.NewReader(body))
}

func (f *fixture) upload(t *testing.T, u *auth.User, id int64, name, body string) {
	t.Helper()
	if up, err := f.send(u, id, name, body); err != nil || up.File == nil {
		t.Fatalf("upload %s: %+v %v", name, up, err)
	}
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func TestFriendUploadReviewFlow(t *testing.T) {
	f := setup(t)
	ctx := context.Background()

	if _, err := f.s.Create(ctx, f.viewer, Details{Title: "x", Category: Book}); !errors.Is(err, ErrCannotUpload) {
		t.Fatalf("viewer without upload: got %v", err)
	}
	r, err := f.s.Create(ctx, f.friend, Details{Title: " 好書: 上 ", Category: Book, Note: "請看"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Submit(ctx, f.friend, r.ID); !errors.Is(err, ErrNoFiles) {
		t.Fatalf("empty submit: got %v", err)
	}
	f.upload(t, f.friend, r.ID, "書/第一冊.txt", "hello")
	f.upload(t, f.friend, r.ID, "書/第一冊.TXT", "hey") // same file on Windows: replaced
	if _, err := f.send(f.friend, r.ID, "big.bin", "12345678"); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("over quota: got %v", err)
	}
	short, err := f.s.StartUpload(ctx, f.friend, r.ID, "short.bin", 4, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.WriteChunk(ctx, f.friend, r.ID, short.ID, 0, 4, strings.NewReader("12")); !errors.Is(err, ErrIncomplete) {
		t.Fatalf("short body: got %v", err)
	}
	if err := f.s.CancelUpload(ctx, f.friend, r.ID, short.ID); err != nil {
		t.Fatal(err)
	}
	// A shortcut Explorer would read to show the folder is kept as text.
	link, err := f.s.StartUpload(ctx, f.friend, r.ID, "官網.URL", 4, "")
	if err != nil || link.Name != "官網.URL.txt" {
		t.Fatalf("shortcut: %+v %v", link, err)
	}
	if err := f.s.CancelUpload(ctx, f.friend, r.ID, link.ID); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"../x", ".hidden", "a//b", ""} {
		if _, err := f.s.StartUpload(ctx, f.friend, r.ID, bad, 1, ""); !errors.Is(err, ErrInvalidFileName) {
			t.Fatalf("name %q: got %v", bad, err)
		}
	}
	if _, err := f.s.Get(ctx, f.viewer, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("draft seen by others: got %v", err)
	}
	r, err = f.s.Submit(ctx, f.friend, r.ID)
	if err != nil || r.Status != Pending || r.FileCount != 1 || r.SizeBytes != 3 {
		t.Fatalf("submit: %+v %v", r, err)
	}
	if _, err := f.s.StartUpload(ctx, f.friend, r.ID, "more.txt", 1, ""); !errors.Is(err, ErrNotDraft) {
		t.Fatalf("upload after submit: got %v", err)
	}
	// What waits for review stays as the admin will see it.
	if _, err := f.s.Update(ctx, f.friend, r.ID, Details{Title: "換掉了", Category: Book}); !errors.Is(err, ErrNotDraft) {
		t.Fatalf("friend edits pending: got %v", err)
	}
	// A friend's upload goes into their own folder, and stays there.
	uploaded := filepath.Join(f.root, "好友", "mika", "好書： 上", "書", "第一冊.txt")
	if !exists(uploaded) {
		t.Fatal("uploaded file missing")
	}

	rev, err := f.s.Reviews(ctx)
	if err != nil || len(rev.Pending) != 1 || rev.StagingBytes != 3 || len(rev.Pending[0].Files) != 1 {
		t.Fatalf("reviews: %+v %v", rev, err)
	}
	if err := f.s.Approve(ctx, f.admin, r.ID); err != nil {
		t.Fatal(err)
	}
	if !exists(uploaded) {
		t.Fatalf("approve moved the folder")
	}
	got, err := f.s.Get(ctx, f.viewer, r.ID)
	if err != nil || got.Status != Published {
		t.Fatalf("viewer after approve: %+v %v", got, err)
	}
	if p, _, err := f.s.FilePath(ctx, got, got.Files[0].ID); err != nil || p != uploaded {
		t.Fatalf("file path %q %v", p, err)
	}
	if _, err := f.s.Update(ctx, f.friend, r.ID, Details{Title: "y", Category: Book}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("friend edits published: got %v", err)
	}
	// Published, the uploader's own upload follows their access like
	// anything else: shut out, they no longer see it.
	shut := &auth.User{ID: f.friend.ID, Role: auth.RoleFriend}
	if _, err := f.s.Get(ctx, shut, r.ID); !errors.Is(err, ErrCannotUse) {
		t.Fatalf("shut-out uploader sees it: got %v", err)
	}
	if CanDownload(shut, got) {
		t.Fatal("shut-out uploader may download it")
	}
	// A resource's links let their guests download: only an uploader let
	// make links who may download it makes them.
	viewOnly := &auth.User{ID: f.friend.ID, Role: auth.RoleFriend, Permissions: auth.Permissions{Resources: auth.AccessView, CanShare: true}}
	downloads := &auth.User{ID: f.friend.ID, Role: auth.RoleFriend, Permissions: auth.Permissions{Resources: auth.AccessDownload, CanShare: true}}
	noLinks := &auth.User{ID: f.friend.ID, Role: auth.RoleFriend, Permissions: auth.Permissions{Resources: auth.AccessDownload}}
	if CanShare(viewOnly, got) || !CanShare(downloads, got) || CanShare(noLinks, got) {
		t.Fatalf("may share: let view %v, let download %v, not let make links %v", CanShare(viewOnly, got),
			CanShare(downloads, got), CanShare(noLinks, got))
	}
	noR18 := &auth.User{ID: f.friend.ID, Role: auth.RoleFriend, Permissions: auth.Permissions{Resources: auth.AccessDownload, CanShare: true}}
	if _, err := f.s.db.Exec(`UPDATE resources SET r18 = 1 WHERE id = ?`, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Get(ctx, noR18, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("uploader without R18 sees it once marked: got %v", err)
	}
	if _, err := f.s.db.Exec(`UPDATE resources SET r18 = 0 WHERE id = ?`, r.ID); err != nil {
		t.Fatal(err)
	}

	token, _, _ := f.shares.Create(ctx, 1, share.Target{Kind: share.KindResource, ID: r.ID}, "7d", "", true)
	if err := f.s.Undo(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if !exists(uploaded) {
		t.Fatal("undo moved the folder")
	}
	if _, err := f.shares.Open(ctx, token, ""); !errors.Is(err, share.ErrInvalid) {
		t.Fatalf("share after undo: got %v", err)
	}

	if err := f.s.Reject(ctx, f.admin, r.ID, "重複了"); err != nil {
		t.Fatal(err)
	}
	// A second decision, as from another tab, finds it decided.
	if err := f.s.Reject(ctx, f.admin, r.ID, "again"); !errors.Is(err, ErrNotPending) {
		t.Fatalf("second reject: %v", err)
	}
	if err := f.s.Approve(ctx, f.admin, r.ID); !errors.Is(err, ErrNotPending) {
		t.Fatalf("approve after reject: %v", err)
	}
	if rev, err := f.s.Reviews(ctx); err != nil || len(rev.Recent) != 1 {
		t.Fatalf("recent: %+v %v", rev, err)
	}
	mine, used, err := f.s.Mine(ctx, f.friend)
	if err != nil || len(mine) != 1 || mine[0].RejectReason != "重複了" || used != 0 {
		t.Fatalf("mine: %+v %d %v", mine, used, err)
	}
	*f.now = f.now.Add(rejectedTTL + time.Hour)
	// Past the time it can be undone, it is no longer listed to undo.
	if rev, err := f.s.Reviews(ctx); err != nil || len(rev.Recent) != 0 {
		t.Fatalf("recent after a week: %+v %v", rev, err)
	}
	if err := f.s.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Get(ctx, f.admin, r.ID); !errors.Is(err, ErrNotFound) || exists(uploaded) {
		t.Fatalf("rejected upload not cleaned up: %v", err)
	}
}

func TestAdminPublishRenameDelete(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	mk := func(title string) *Resource {
		r, err := f.s.Create(ctx, f.admin, Details{Title: title, Category: Software})
		if err != nil {
			t.Fatal(err)
		}
		f.upload(t, f.admin, r.ID, "setup.exe", "MZ")
		if r, err = f.s.Submit(ctx, f.admin, r.ID); err != nil || r.Status != Published {
			t.Fatalf("admin submit: %+v %v", r, err)
		}
		return r
	}
	a, b := mk("工具"), mk("工具")
	if !exists(filepath.Join(f.root, "軟體", "工具", "setup.exe")) ||
		!exists(filepath.Join(f.root, "軟體", "工具 (2)", "setup.exe")) {
		t.Fatal("published folders not numbered")
	}
	// Sent again, a published file is replaced and the old one kept in
	// the trash.
	f.upload(t, f.admin, a.ID, "SETUP.exe", "MZ2")
	if b, err := os.ReadFile(filepath.Join(f.root, "軟體", "工具", "setup.exe")); err != nil || string(b) != "MZ2" {
		t.Fatalf("replaced = %q %v", b, err)
	}
	old, err := filepath.Glob(filepath.Join(f.root, filepath.FromSlash(library.TrashDir), "*-replaced-*", "setup.exe"))
	if err != nil || len(old) != 1 {
		t.Fatalf("replaced file in the trash: %v %v", old, err)
	}
	if b, err := os.ReadFile(old[0]); err != nil || string(b) != "MZ" {
		t.Fatalf("trashed = %q %v", b, err)
	}
	if _, err := f.s.Update(ctx, f.admin, b.ID, Details{Title: "新工具", Category: Music}); err != nil {
		t.Fatal(err)
	}
	// Renamed, it stays where it is.
	if !exists(filepath.Join(f.root, "軟體", "工具 (2)", "setup.exe")) {
		t.Fatal("rename moved the folder")
	}
	wall, err := f.s.List(ctx, f.viewer, "", "新", SortNewest)
	if err != nil || len(wall.Resources) != 1 || wall.Counts[Software] != 1 || wall.Counts[Music] != 1 {
		t.Fatalf("list: %+v %v", wall, err)
	}
	// The older one, downloaded more, leads when sorted by downloads.
	f.s.CountDownload(ctx, a.ID)
	order := func(sort Sort) []int64 {
		t.Helper()
		wall, err := f.s.List(ctx, f.viewer, "", "", sort)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, r := range wall.Resources {
			ids = append(ids, r.ID)
		}
		return ids
	}
	if got := order(SortPopular); !slices.Equal(got, []int64{a.ID, b.ID}) {
		t.Errorf("popular order: %v", got)
	}
	if got := order(SortTitle); !slices.Equal(got, []int64{a.ID, b.ID}) { // 工具 before 新工具
		t.Errorf("title order: %v", got)
	}
	if err := f.s.Delete(ctx, f.admin, a.ID); err != nil {
		t.Fatal(err)
	}
	trash, _ := os.ReadDir(filepath.Join(f.root, ".hako", "trash"))
	if len(trash) != 2 || exists(filepath.Join(f.root, "軟體", "工具")) {
		t.Fatalf("delete did not go to the trash: %v", trash)
	}
	*f.now = f.now.Add(TrashKept + time.Hour)
	if err := f.s.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	if trash, _ := os.ReadDir(filepath.Join(f.root, ".hako", "trash")); len(trash) != 0 {
		t.Fatal("old trash kept")
	}
}

func TestImportFolder(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	src := filepath.Join(t.TempDir(), "相簿")
	for name, body := range map[string]string{"01.flac": "a", "disc2/02.flac": "bb", ".DS_Store": "x"} {
		p := filepath.Join(src, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	id, _, err := f.s.StartImport(ctx, f.admin, ImportRequest{Source: src, Mode: place.ModeCopy,
		Details: Details{Category: Music}})
	if err != nil {
		t.Fatal(err)
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { f.jobs.Run(runCtx); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		r, err := f.s.Get(ctx, f.viewer, id)
		if err == nil && r.FileCount == 2 {
			if r.Title != "相簿" || r.SizeBytes != 3 || r.Files[1].Name != "disc2/02.flac" {
				t.Fatalf("imported: %+v", r)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("import did not finish: %+v %v", r, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	if !exists(filepath.Join(f.root, "音樂", "相簿", "disc2", "02.flac")) {
		t.Fatal("file not placed")
	}
	// A search finds the album by a file inside it, and says which.
	w, err := f.s.List(ctx, f.viewer, "", "02.FLAC", SortNewest)
	if err != nil || len(w.Resources) != 1 || w.Resources[0].MatchedFile != "disc2/02.flac" {
		t.Fatalf("search by file name: %+v %v", w, err)
	}
	if w, _ = f.s.List(ctx, f.viewer, "", "相簿", SortNewest); len(w.Resources) != 1 || w.Resources[0].MatchedFile != "" {
		t.Fatalf("search by title: %+v", w)
	}
	if found, err := f.s.Search(ctx, "01.flac", 5, false); err != nil || len(found) != 1 {
		t.Fatalf("quick search by file name: %+v %v", found, err)
	}
}

// A folder dropped into the library is moved in; one already where it
// belongs stays there, and what a move empties is removed.
func TestImportFromLibrary(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	drop := func(rel string) string {
		p := filepath.Join(f.root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	drop("電子書/三體/卷一/三體.epub")
	drop("其他/[下載] 工具/setup.exe")
	inPlace := filepath.Join(f.root, "電子書", "三體")
	elsewhere := filepath.Join(f.root, "其他", "[下載] 工具")

	if _, _, err := f.s.StartImport(ctx, f.admin, ImportRequest{Source: inPlace, Mode: place.ModeLink,
		Details: Details{Category: Book}}); !errors.Is(err, library.ErrMoveOnly) {
		t.Fatalf("link from the library: %v", err)
	}
	a, _, err := f.s.StartImport(ctx, f.admin, ImportRequest{Source: inPlace, Mode: place.ModeMove,
		Details: Details{Category: Book}})
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := f.s.StartImport(ctx, f.admin, ImportRequest{Source: elsewhere, Mode: place.ModeMove,
		Details: Details{Title: "工具", Category: Software}})
	if err != nil {
		t.Fatal(err)
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { f.jobs.Run(runCtx); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		ra, errA := f.s.Get(ctx, f.viewer, a)
		rb, errB := f.s.Get(ctx, f.viewer, b)
		// The emptied folder goes after the files are counted.
		if errA == nil && errB == nil && ra.FileCount == 1 && rb.FileCount == 1 && !exists(elsewhere) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("imports did not finish: %+v %v / %+v %v", ra, errA, rb, errB)
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	if !exists(filepath.Join(inPlace, "卷一", "三體.epub")) || exists(filepath.Join(f.root, "電子書", "三體 (2)")) {
		t.Fatal("the book did not stay where it was")
	}
	if !exists(filepath.Join(f.root, "軟體", "工具", "setup.exe")) || exists(elsewhere) {
		t.Fatal("the tool was not moved, or its empty folder was left")
	}
}

// TestRemoveFileGoesToTrash checks that a file taken out of a published
// resource is kept in the trash, not deleted.
func TestRemoveFileGoesToTrash(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	r, err := f.s.Create(ctx, f.admin, Details{Title: "工具", Category: Software})
	if err != nil {
		t.Fatal(err)
	}
	f.upload(t, f.admin, r.ID, "docs/readme.txt", "hi")
	f.upload(t, f.admin, r.ID, "setup.exe", "MZ")
	if _, err := f.s.Submit(ctx, f.admin, r.ID); err != nil {
		t.Fatal(err)
	}
	if r, err = f.s.Get(ctx, f.admin, r.ID); err != nil {
		t.Fatal(err)
	}
	var fileID int64
	for _, file := range r.Files {
		if file.Name == "docs/readme.txt" {
			fileID = file.ID
		}
	}
	if err := f.s.RemoveFile(ctx, f.friend, r.ID, fileID); err == nil {
		t.Fatal("a friend removed the admin's file")
	}
	if err := f.s.RemoveFile(ctx, f.admin, r.ID, fileID); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(f.root, "軟體", "工具", "docs", "readme.txt")) {
		t.Fatal("file still in the resource")
	}
	trash, _ := os.ReadDir(filepath.Join(f.root, ".hako", "trash"))
	if len(trash) != 1 {
		t.Fatalf("trash = %v", trash)
	}
	kept, err := os.ReadFile(filepath.Join(f.root, ".hako", "trash", trash[0].Name(), "readme.txt"))
	if err != nil || string(kept) != "hi" {
		t.Fatalf("trash copy = %q %v", kept, err)
	}
	if r, err = f.s.Get(ctx, f.admin, r.ID); err != nil || len(r.Files) != 1 {
		t.Fatalf("after remove: %+v %v", r, err)
	}
}

// TestSearchPutsTitlesFirst checks that a resource named for the search
// comes before a newer one that only holds a file named for it.
func TestSearchPutsTitlesFirst(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	publish := func(title, file string) {
		t.Helper()
		r, err := f.s.Create(ctx, f.admin, Details{Title: title, Category: Music})
		if err != nil {
			t.Fatal(err)
		}
		f.upload(t, f.admin, r.ID, file, "x")
		if _, err := f.s.Submit(ctx, f.admin, r.ID); err != nil {
			t.Fatal(err)
		}
	}
	publish("01 精選", "a.flac")
	publish("原聲帶", "01.flac")
	got, err := f.s.Search(ctx, "01", 1, false)
	if err != nil || len(got) != 1 || got[0].Title != "01 精選" {
		t.Fatalf("limit 1: %+v %v", got, err)
	}
	got, err = f.s.Search(ctx, "01", 8, false)
	if err != nil || len(got) != 2 || got[0].Title != "01 精選" || got[1].MatchedFile != "01.flac" {
		t.Fatalf("limit 8: %+v %v", got, err)
	}
}

// TestTrashCountsAgainstQuota checks that deleting an upload does not make
// room for another until the trash lets it go.
func TestTrashCountsAgainstQuota(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	used := func(want int64) {
		t.Helper()
		if n, err := f.s.UsedBytes(ctx, f.friend.ID); err != nil || n != want {
			t.Fatalf("used = %d %v, want %d", n, err, want)
		}
	}
	r, err := f.s.Create(ctx, f.friend, Details{Title: "書", Category: Book})
	if err != nil {
		t.Fatal(err)
	}
	f.upload(t, f.friend, r.ID, "a.txt", "12345")
	f.upload(t, f.friend, r.ID, "b.txt", "123")
	used(8)
	if r, err = f.s.Get(ctx, f.friend, r.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.s.RemoveFile(ctx, f.friend, r.ID, r.Files[0].ID); err != nil {
		t.Fatal(err)
	}
	used(8)
	if err := f.s.Delete(ctx, f.friend, r.ID); err != nil {
		t.Fatal(err)
	}
	used(8)
	if _, err := f.send(f.friend, mustCreate(t, f), "c.txt", "123"); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("over quota: got %v", err)
	}

	*f.now = f.now.Add(TrashKept + time.Hour)
	if err := f.s.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	used(0)

	// A rejected upload stopped counting when it was turned down; deleting
	// it does not count it again.
	id := mustCreate(t, f)
	f.upload(t, f.friend, id, "d.txt", "1234")
	if _, err := f.s.Submit(ctx, f.friend, id); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Reject(ctx, f.admin, id, ""); err != nil {
		t.Fatal(err)
	}
	used(0)
	if err := f.s.Delete(ctx, f.friend, id); err != nil {
		t.Fatal(err)
	}
	used(0)
}

func mustCreate(t *testing.T, f *fixture) int64 {
	t.Helper()
	r, err := f.s.Create(context.Background(), f.friend, Details{Title: "又一本", Category: Book})
	if err != nil {
		t.Fatal(err)
	}
	return r.ID
}

// Taking upload away stops a draft already under way, not just new ones.
func TestUploadTakenAwayStopsDrafts(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	r, err := f.s.Create(ctx, f.friend, Details{Title: "書", Category: Book})
	if err != nil {
		t.Fatal(err)
	}
	f.upload(t, f.friend, r.ID, "a.txt", "x")
	f.friend.CanUpload = false
	if _, err := f.send(f.friend, r.ID, "b.txt", "y"); !errors.Is(err, ErrCannotUpload) {
		t.Errorf("upload after permission was taken: %v", err)
	}
	if _, err := f.s.Submit(ctx, f.friend, r.ID); !errors.Is(err, ErrCannotUpload) {
		t.Errorf("submit after permission was taken: %v", err)
	}
}

// A resource still being imported stays, in its folder, until the import
// is over, and one whose import failed takes the failed job with it, so a
// later resource given its id is not filled by a retry.
func TestDeleteWaitsForImport(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	src := filepath.Join(t.TempDir(), "工具")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.exe"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	id, jobID, err := f.s.StartImport(ctx, f.admin, ImportRequest{Source: src, Mode: place.ModeCopy,
		Details: Details{Category: Software}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.Delete(ctx, f.admin, id); !errors.Is(err, jobs.ErrImporting) {
		t.Fatalf("delete while importing: %v", err)
	}
	// Its name and note can change meanwhile: its folder stays.
	if _, err := f.s.Update(ctx, f.admin, id, Details{Title: "工具", Category: Software, Note: "新"}); err != nil {
		t.Fatalf("note while importing: %v", err)
	}
	if _, err := f.s.db.Exec(`UPDATE jobs SET status = ? WHERE id = ?`, jobs.Failed, jobID); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Delete(ctx, f.admin, id); err != nil {
		t.Fatal(err)
	}
	if _, err := f.jobs.Get(ctx, jobID); !errors.Is(err, jobs.ErrNotFound) {
		t.Errorf("failed import kept: %v", err)
	}
}

// A source is imported once at a time, and a move whose source is away
// before it placed anything fails, to be run again, instead of leaving
// the resource empty.
func TestImportSourceAwayOrTwice(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	dir := t.TempDir()
	src := filepath.Join(dir, "工具")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.exe"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	req := ImportRequest{Source: src, Mode: place.ModeMove, Details: Details{Title: "工具 A", Category: Software}}
	id, jobID, err := f.s.StartImport(ctx, f.admin, req)
	if err != nil {
		t.Fatal(err)
	}
	req.Title = "工具 B"
	if _, _, err := f.s.StartImport(ctx, f.admin, req); !errors.Is(err, jobs.ErrImporting) {
		t.Fatalf("imported twice: %v", err)
	}
	job, err := f.jobs.Get(ctx, jobID)
	if err != nil {
		t.Fatal(err)
	}
	away := filepath.Join(dir, "away")
	if err := os.Rename(src, away); err != nil {
		t.Fatal(err)
	}
	if err := f.s.runImport(ctx, job, func(int, int) {}); err == nil {
		t.Fatal("import with its source away done")
	}
	if err := os.Rename(away, src); err != nil {
		t.Fatal(err)
	}
	for range 2 { // once more after the move took the source along
		if err := f.s.runImport(ctx, job, func(int, int) {}); err != nil {
			t.Fatal(err)
		}
	}
	if r, err := f.s.Get(ctx, f.admin, id); err != nil || r.FileCount != 1 {
		t.Fatalf("imported: %+v %v", r, err)
	}
}

// A friend keeps at most maxOpen drafts and resources waiting for review.
func TestOpenDraftsCapped(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for i := range maxOpen {
		if _, err := f.s.Create(ctx, f.friend, Details{Title: fmt.Sprintf("d%d", i), Category: Software}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.s.Create(ctx, f.friend, Details{Title: "one more", Category: Software}); !errors.Is(err, ErrTooManyOpen) {
		t.Fatalf("Create past the cap = %v", err)
	}
	if _, err := f.s.Create(ctx, f.admin, Details{Title: "admin's", Category: Software}); err != nil {
		t.Fatalf("the admin is capped: %v", err)
	}
}

// A removal looks at the resource again once it holds the lock: one
// submitted (or approved) since it was read is not the one to remove.
func TestRemoveLooksAgain(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	r, err := f.s.Create(ctx, f.friend, Details{Title: "draft", Category: Software})
	if err != nil {
		t.Fatal(err)
	}
	id := r.ID
	// Submitted after a cleanup listed it as an idle draft.
	if _, err := f.s.db.Exec(`UPDATE resources SET status = 'pending' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	onlyDraft := func(r *Resource) error {
		if r.Status != Draft {
			return errChanged
		}
		return nil
	}
	if err := f.s.remove(ctx, id, false, onlyDraft); !errors.Is(err, errChanged) {
		t.Fatalf("remove: %v", err)
	}
	if _, err := f.s.byID(ctx, id); err != nil {
		t.Fatalf("submitted upload removed: %v", err)
	}
}

// A move cut short after placing a file but before recording it records
// the file on the next run, whose scan of the source no longer finds it.
func TestImportMoveCutShort(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	dir := t.TempDir()
	for _, tc := range []struct{ title, source, placed string }{
		{"兩個檔案", "兩個", "a.exe"},
		{"一個檔案", "one.exe", "one.exe"},
	} {
		src := filepath.Join(dir, tc.source)
		if tc.source == "兩個" {
			for _, n := range []string{"a.exe", "b.exe"} {
				if err := os.MkdirAll(src, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(src, n), []byte(n), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		} else if err := os.WriteFile(src, []byte("one"), 0o644); err != nil {
			t.Fatal(err)
		}
		id, jobID, err := f.s.StartImport(ctx, f.admin, ImportRequest{Source: src, Mode: place.ModeMove,
			Details: Details{Title: tc.title, Category: Software}})
		if err != nil {
			t.Fatal(err)
		}
		r, err := f.s.byID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		// Moved, then the service stopped before recording it.
		from := src
		if tc.source == "兩個" {
			from = filepath.Join(src, tc.placed)
		}
		to := filepath.Join(f.root, filepath.FromSlash(r.folder), tc.placed)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
		job, err := f.jobs.Get(ctx, jobID)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.s.runImport(ctx, job, func(int, int) {}); err != nil {
			t.Fatalf("%s: %v", tc.title, err)
		}
		want := 1
		if tc.source == "兩個" {
			want = 2
		}
		if got, err := f.s.Get(ctx, f.admin, id); err != nil || got.FileCount != want {
			t.Fatalf("%s: %+v %v", tc.title, got, err)
		}
	}
}

// Deleting a resource trashes its own files; one the owner put in its
// folder by hand stays.
func TestDeleteLeavesOwnersFiles(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	r, err := f.s.Create(ctx, f.admin, Details{Title: "工具", Category: Software})
	if err != nil {
		t.Fatal(err)
	}
	f.upload(t, f.admin, r.ID, "setup.exe", "MZ")
	if _, err := f.s.Submit(ctx, f.admin, r.ID); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(f.root, "軟體", "工具")
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Delete(ctx, f.admin, r.ID); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(dir, "setup.exe")) || !exists(filepath.Join(dir, "notes.txt")) {
		t.Fatal("delete took the wrong files")
	}
	if got, _ := filepath.Glob(filepath.Join(f.root, ".hako", "trash", "*", "setup.exe")); len(got) != 1 {
		t.Fatalf("trashed = %v", got)
	}
}

func TestFriendSkipsReview(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.friend.SkipReview = true
	// Two uploads of one name each get a folder of their own.
	first, err := f.s.Create(ctx, f.friend, Details{Title: "同名", Category: Other})
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.s.Create(ctx, f.friend, Details{Title: "同名", Category: Other})
	if err != nil {
		t.Fatal(err)
	}
	f.upload(t, f.friend, first.ID, "a.txt", "a")
	f.upload(t, f.friend, second.ID, "b.txt", "b")
	r, err := f.s.Submit(ctx, f.friend, second.ID)
	if err != nil || r.Status != Published {
		t.Fatalf("submit: %+v %v", r, err)
	}
	if !exists(filepath.Join(f.root, "好友", "mika", "同名 (2)", "b.txt")) || !exists(filepath.Join(f.root, "好友", "mika", "同名", "a.txt")) {
		t.Fatal("uploads not in the friend's folder")
	}
}
