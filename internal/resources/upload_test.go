package resources

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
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

	up, err := f.s.StartUpload(ctx, f.friend, r.ID, "a.bin", 6)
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

	// Starting the same file again picks up where it stopped.
	again, err := f.s.StartUpload(ctx, f.friend, r.ID, "A.bin", 6)
	if err != nil || again.ID != up.ID || again.Received != 2 {
		t.Fatalf("resume: %+v %v", again, err)
	}
	// The 6 bytes under way count against the quota of 10.
	if _, err := f.s.StartUpload(ctx, f.friend, r.ID, "b.bin", 5); !errors.Is(err, ErrQuotaExceeded) {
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
	c, err := f.s.StartUpload(ctx, f.friend, r.ID, "c.bin", 3)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.WriteChunk(ctx, f.friend, r.ID, c.ID, 0, 1, strings.NewReader("x")); err != nil {
		t.Fatal(err)
	}
	c2, err := f.s.StartUpload(ctx, f.friend, r.ID, "c.bin", 2)
	if err != nil || c2.ID == c.ID || c2.Received != 0 {
		t.Fatalf("new size: %+v %v", c2, err)
	}

	// An empty file is added at once.
	if e, err := f.s.StartUpload(ctx, f.friend, r.ID, "empty.txt", 0); err != nil || e.File == nil {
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
	if _, err := f.s.UploadStatus(ctx, f.friend, r.ID, c2.ID); !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("stale upload kept: %v", err)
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
	up, err := f.s.StartUpload(ctx, f.friend, r.ID, "big.bin", 4)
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
