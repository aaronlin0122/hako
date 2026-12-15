package resources

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPiecewiseUpload(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	r, err := f.s.Create(ctx, f.friend, Details{Title: "分段", Category: Book})
	if err != nil {
		t.Fatal(err)
	}

	up, err := f.s.StartUpload(ctx, f.friend, r.ID, "a.bin", 6, "")
	if err != nil {
		t.Fatal(err)
	}
	if up, err = f.s.WriteChunk(ctx, f.friend, r.ID, up.ID, 0, 2, strings.NewReader("ab")); err != nil || up.Received != 2 || up.File != nil {
		t.Fatalf("first piece: %+v %v", up, err)
	}
	var off *OffsetError
	if _, err := f.s.WriteChunk(ctx, f.friend, r.ID, up.ID, 0, 2, strings.NewReader("ab")); !errors.As(err, &off) || off.Received != 2 {
		t.Fatalf("repeated piece: got %v", err)
	}
	if _, err := f.s.WriteChunk(ctx, f.friend, r.ID, up.ID, 2, 5, strings.NewReader("cdefg")); !errors.Is(err, ErrIncomplete) {
		t.Fatalf("past the end: got %v", err)
	}
	if _, err := f.s.WriteChunk(ctx, f.friend, r.ID, up.ID, 2, MaxChunk+1, strings.NewReader("")); !errors.Is(err, ErrChunkTooBig) {
		t.Fatalf("huge piece: got %v", err)
	}
	if _, err := f.s.UploadStatus(ctx, f.viewer, r.ID, up.ID); err == nil {
		t.Fatal("someone else saw the upload")
	}
	// It is listed as unfinished, to its uploader only, and cancelling it
	// takes it off.
	if list, err := f.s.Unfinished(ctx, f.friend, r.ID); err != nil || len(list) != 1 || list[0].ID != up.ID ||
		list[0].Received != 2 || !list[0].Expires.Equal(f.now.Add(uploadTTL).Truncate(time.Second)) {
		t.Fatalf("unfinished = %+v, %v", list, err)
	}
	if list, err := f.s.Unfinished(ctx, f.admin, r.ID); err != nil || len(list) != 0 {
		t.Fatalf("another's unfinished = %+v, %v", list, err)
	}
	gone, err := f.s.StartUpload(ctx, f.friend, r.ID, "gone.bin", 2, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.CancelUpload(ctx, f.friend, r.ID, gone.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := f.s.Unfinished(ctx, f.friend, r.ID); len(list) != 1 {
		t.Fatalf("cancelled upload still listed: %+v", list)
	}

	// Starting the same file again picks up where it stopped.
	again, err := f.s.StartUpload(ctx, f.friend, r.ID, "A.bin", 6, "")
	if err != nil || again.ID != up.ID || again.Received != 2 {
		t.Fatalf("resume: %+v %v", again, err)
	}
	// The 6 bytes under way count against the quota of 10.
	if _, err := f.s.StartUpload(ctx, f.friend, r.ID, "b.bin", 5, ""); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("quota with an upload under way: got %v", err)
	}
	if up, err = f.s.WriteChunk(ctx, f.friend, r.ID, up.ID, 2, 4, strings.NewReader("cdef")); err != nil || up.File == nil {
		t.Fatalf("last piece: %+v %v", up, err)
	}
	if b, err := os.ReadFile(filepath.Join(f.root, ".hako", "uploads", "1", "a.bin")); err != nil || string(b) != "abcdef" {
		t.Fatalf("file: %q %v", b, err)
	}
	if _, err := f.s.UploadStatus(ctx, f.friend, r.ID, up.ID); !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("finished upload still there: %v", err)
	}

	// A different size starts over.
	c, err := f.s.StartUpload(ctx, f.friend, r.ID, "c.bin", 3, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.WriteChunk(ctx, f.friend, r.ID, c.ID, 0, 1, strings.NewReader("x")); err != nil {
		t.Fatal(err)
	}
	c2, err := f.s.StartUpload(ctx, f.friend, r.ID, "c.bin", 2, "")
	if err != nil || c2.ID == c.ID || c2.Received != 0 {
		t.Fatalf("new size: %+v %v", c2, err)
	}

	// So does another file of the same name and size: only the same file,
	// by its first and last bytes, is taken up again.
	d, err := f.s.StartUpload(ctx, f.friend, r.ID, "d.bin", 2, "a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.WriteChunk(ctx, f.friend, r.ID, d.ID, 0, 1, strings.NewReader("x")); err != nil {
		t.Fatal(err)
	}
	if same, err := f.s.StartUpload(ctx, f.friend, r.ID, "d.bin", 2, "a"); err != nil || same.ID != d.ID || same.Received != 1 {
		t.Fatalf("same file: %+v %v", same, err)
	}
	if other, err := f.s.StartUpload(ctx, f.friend, r.ID, "d.bin", 2, "b"); err != nil || other.ID == d.ID || other.Received != 0 {
		t.Fatalf("another file: %+v %v", other, err)
	}

	// An empty file is added at once.
	if e, err := f.s.StartUpload(ctx, f.friend, r.ID, "empty.txt", 0, ""); err != nil || e.File == nil {
		t.Fatalf("empty file: %+v %v", e, err)
	}

	// Uploads left alone for a day are cleaned up with their bytes, and so
	// are stray partial files.
	stray := filepath.Join(f.root, ".hako", "partial", "999")
	if err := os.WriteFile(stray, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(uploadTTL + time.Hour)
	if _, err := f.s.Submit(ctx, f.friend, r.ID); err != nil { // keep the draft itself
		t.Fatal(err)
	}
	if err := f.s.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := f.s.db.QueryRow(`SELECT COUNT(*) FROM uploads WHERE id = ?`, c2.ID).Scan(&left); err != nil || left != 0 {
		t.Fatalf("stale upload kept: %d %v", left, err)
	}
	if exists(stray) || exists(partialPath(f.root, c2.ID)) {
		t.Fatal("partial files kept")
	}
}

// A draft that is still receiving a large file is not cleaned up as
// untouched, even though no file has finished for two days.
func TestDraftKeptWhileUploading(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	r, err := f.s.Create(ctx, f.friend, Details{Title: "大檔", Category: Software})
	if err != nil {
		t.Fatal(err)
	}
	up, err := f.s.StartUpload(ctx, f.friend, r.ID, "big.bin", 4, "")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		*f.now = f.now.Add(20 * time.Hour)
		if _, err := f.s.WriteChunk(ctx, f.friend, r.ID, up.ID, int64(i), 1, strings.NewReader("x")); err != nil {
			t.Fatal(err)
		}
	}
	*f.now = f.now.Add(time.Hour) // 61 hours after the last finished change
	if err := f.s.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Get(ctx, f.friend, r.ID); err != nil {
		t.Fatalf("draft with a live upload removed: %v", err)
	}

	// Left alone past the draft's time: gone.
	*f.now = f.now.Add(draftTTL)
	if err := f.s.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Get(ctx, f.friend, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("abandoned draft kept: %v", err)
	}
}

// An upload whose bytes all came but could not be put in place finishes
// when started again or sent an empty last piece; names a folder holds, or
// another person sends, are refused at the start; device names are renamed.
func TestUploadEdgeCases(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	r, err := f.s.Create(ctx, f.friend, Details{Title: "邊角", Category: Book})
	if err != nil {
		t.Fatal(err)
	}
	stuck := func(name string) *Upload {
		t.Helper()
		up, err := f.s.StartUpload(ctx, f.friend, r.ID, name, 2, "")
		if err != nil {
			t.Fatal(err)
		}
		// As if the rename after the last piece had failed.
		if err := os.WriteFile(partialPath(f.root, up.ID), []byte("ok"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.db.Exec(`UPDATE uploads SET received_bytes = 2 WHERE id = ?`, up.ID); err != nil {
			t.Fatal(err)
		}
		return up
	}
	a := stuck("a.txt")
	if up, err := f.s.StartUpload(ctx, f.friend, r.ID, "a.txt", 2, ""); err != nil || up.ID != a.ID || up.File == nil {
		t.Fatalf("restart of a stuck upload: %+v %v", up, err)
	}
	b := stuck("b.txt")
	if up, err := f.s.WriteChunk(ctx, f.friend, r.ID, b.ID, 2, 0, strings.NewReader("")); err != nil || up.File == nil {
		t.Fatalf("empty last piece: %+v %v", up, err)
	}

	if _, err := f.s.StartUpload(ctx, f.friend, r.ID, "a.txt/x", 1, ""); !errors.Is(err, ErrNameClash) {
		t.Fatalf("file inside a file: %v", err)
	}
	if _, err := f.s.StartUpload(ctx, f.friend, r.ID, "d/x.txt", 0, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.StartUpload(ctx, f.friend, r.ID, "D", 1, ""); !errors.Is(err, ErrNameClash) {
		t.Fatalf("file over a folder: %v", err)
	}

	if _, err := f.s.StartUpload(ctx, f.friend, r.ID, "mine.bin", 2, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.StartUpload(ctx, f.admin, r.ID, "MINE.bin", 2, ""); !errors.Is(err, ErrUploadTaken) {
		t.Fatalf("another person's upload: %v", err)
	}
	*f.now = f.now.Add(abandonedUpload)
	if up, err := f.s.StartUpload(ctx, f.admin, r.ID, "MINE.bin", 2, ""); err != nil || up.Received != 0 {
		t.Fatalf("taking over an abandoned upload: %+v %v", up, err)
	}
	if _, err := f.s.db.Exec(`INSERT INTO uploads (resource_id, user_id, name, size_bytes, created_at, updated_at)
		VALUES (?, 1, 'Mine.BIN', 2, 0, 0)`, r.ID); err == nil {
		t.Fatal("two uploads of one name in different case")
	}

	for in, want := range map[string]string{"con.txt": "con_.txt", "x/AUX": "x/AUX_"} {
		if up, err := f.s.StartUpload(ctx, f.friend, r.ID, in, 0, ""); err != nil || up.File == nil || up.File.Name != want {
			t.Fatalf("%s: %+v %v", in, up, err)
		}
	}
	for _, bad := range []string{"..", "\x01.hako", strings.Repeat("長", 256)} {
		if _, err := f.s.StartUpload(ctx, f.friend, r.ID, bad, 1, ""); !errors.Is(err, ErrInvalidFileName) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
}

// Uploads started at once cannot each take the same room in the quota.
func TestUploadsStartedTogether(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	r, err := f.s.Create(ctx, f.friend, Details{Title: "一起", Category: Book})
	if err != nil {
		t.Fatal(err)
	}
	// Connections ready for every start, so they run side by side.
	f.s.db.SetMaxIdleConns(50)
	conns := make([]*sql.Conn, 50)
	for i := range conns {
		if conns[i], err = f.s.db.Conn(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range conns {
		c.Close()
	}
	var wg sync.WaitGroup
	var started atomic.Int32
	for i := range 50 {
		wg.Go(func() {
			if _, err := f.s.StartUpload(ctx, f.friend, r.ID, fmt.Sprintf("%d.bin", i), 6, ""); err == nil {
				started.Add(1)
			} else if !errors.Is(err, ErrQuotaExceeded) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := started.Load(); n != 1 {
		t.Fatalf("%d uploads of 6 bytes started within a quota of 10", n)
	}
}

// Names that differ only in case are one name in every script, as on Windows.
func TestUploadNamesFoldCase(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	r, err := f.s.Create(ctx, f.friend, Details{Title: "大小寫", Category: Book})
	if err != nil {
		t.Fatal(err)
	}
	up, err := f.s.StartUpload(ctx, f.friend, r.ID, "Äpfel.bin", 4, "")
	if err != nil {
		t.Fatal(err)
	}
	again, err := f.s.StartUpload(ctx, f.friend, r.ID, "äPFEL.bin", 4, "")
	if err != nil || again.ID != up.ID {
		t.Fatalf("same name in another case: %+v %v", again, err)
	}
	if up, err = f.s.WriteChunk(ctx, f.friend, r.ID, up.ID, 0, 4, strings.NewReader("abcd")); err != nil || up.File == nil {
		t.Fatalf("write: %+v %v", up, err)
	}
	// Sent again in another case, the file keeps its name and is replaced.
	up, err = f.s.StartUpload(ctx, f.friend, r.ID, "ÄPFEL.BIN", 2, "")
	if err != nil || up.Name != "Äpfel.bin" {
		t.Fatalf("replacing: %+v %v", up, err)
	}
}

// An upload under way counts as used until it is in, and submitting the
// resource lets go of the ones that can no longer arrive.
func TestSubmitDropsUploads(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	r, err := f.s.Create(ctx, f.friend, Details{Title: "送出", Category: Book})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.StartUpload(ctx, f.friend, r.ID, "a.txt", 1, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.StartUpload(ctx, f.friend, r.ID, "b.bin", 4, ""); err != nil {
		t.Fatal(err)
	}
	if used, err := f.s.UsedBytes(ctx, f.friend.ID); err != nil || used != 5 {
		t.Fatalf("used = %d %v, want 5", used, err)
	}
	up, err := f.s.StartUpload(ctx, f.friend, r.ID, "a.txt", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.WriteChunk(ctx, f.friend, r.ID, up.ID, 0, 1, strings.NewReader("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Submit(ctx, f.friend, r.ID); err != nil {
		t.Fatal(err)
	}
	if used, err := f.s.UsedBytes(ctx, f.friend.ID); err != nil || used != 1 {
		t.Fatalf("after submitting, used = %d %v, want 1", used, err)
	}
}

// Folders that differ only in case are one folder on Windows: a new file
// goes into the one already there.
func TestUploadFoldersFoldCase(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	r, err := f.s.Create(ctx, f.friend, Details{Title: "光碟", Category: Book})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.StartUpload(ctx, f.friend, r.ID, "Disc1/Ä/01.flac", 0, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.StartUpload(ctx, f.friend, r.ID, "Other/x.txt", 3, ""); err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{
		"disc1/ä/02.flac": "Disc1/Ä/02.flac",
		"DISC1/03.flac":   "Disc1/03.flac",
		"other/y.txt":     "Other/y.txt",
		"Disc10/04.flac":  "Disc10/04.flac",
	} {
		up, err := f.s.StartUpload(ctx, f.friend, r.ID, in, 0, "")
		if err != nil || up.Name != want {
			t.Errorf("%s: %+v %v, want %s", in, up, err, want)
		}
	}
}

func TestSubmitWhileAFileComesIn(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	r, err := f.s.Create(ctx, f.friend, Details{Title: "送出", Category: Book})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.send(f.friend, r.ID, "done.txt", "x"); err != nil {
		t.Fatal(err)
	}
	up, err := f.s.StartUpload(ctx, f.friend, r.ID, "late.bin", 4, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.WriteChunk(ctx, f.friend, r.ID, up.ID, 0, 2, strings.NewReader("ab")); err != nil {
		t.Fatal(err)
	}
	// A request is writing to it as the draft goes for review: submitting
	// leaves it, and its last piece is then refused, and it is let go.
	if !f.s.claimUpload(up.ID) {
		t.Fatal("upload busy")
	}
	if _, err := f.s.Submit(ctx, f.friend, r.ID); err != nil {
		t.Fatal(err)
	}
	f.s.releaseUpload(up.ID)
	if _, err := f.s.WriteChunk(ctx, f.friend, r.ID, up.ID, 2, 2, strings.NewReader("cd")); !errors.Is(err, ErrNotDraft) {
		t.Fatalf("last piece after submitting: got %v", err)
	}
	if _, err := f.s.UploadStatus(ctx, f.friend, r.ID, up.ID); err == nil {
		t.Fatal("refused upload still held")
	}
	if _, err := f.s.Submit(ctx, f.friend, r.ID); !errors.Is(err, ErrNotDraft) {
		t.Fatalf("submitted twice: got %v", err)
	}
}

// A file being replaced counts once: the upload in its place holds only
// what it adds.
func TestReplacingCountsOnce(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.friend.UploadQuotaBytes = 10
	r, err := f.s.Create(ctx, f.friend, Details{Title: "換檔", Category: Software})
	if err != nil {
		t.Fatal(err)
	}
	up, err := f.s.StartUpload(ctx, f.friend, r.ID, "a.bin", 8, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.WriteChunk(ctx, f.friend, r.ID, up.ID, 0, 8, strings.NewReader("aaaaaaaa")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.StartUpload(ctx, f.friend, r.ID, "a.bin", 9, ""); err != nil {
		t.Fatal(err)
	}
	if used, err := f.s.UsedBytes(ctx, f.friend.ID); err != nil || used != 9 {
		t.Fatalf("used = %d %v, want 9", used, err)
	}
	if _, err := f.s.StartUpload(ctx, f.friend, r.ID, "b.bin", 1, ""); err != nil {
		t.Fatalf("a file that fits: %v", err)
	}
	if _, err := f.s.StartUpload(ctx, f.friend, r.ID, "c.bin", 1, ""); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("over the quota: %v", err)
	}
	// Started again, the replacement still fits.
	if _, err := f.s.StartUpload(ctx, f.friend, r.ID, "a.bin", 9, ""); err != nil {
		t.Fatalf("resumed: %v", err)
	}
}
