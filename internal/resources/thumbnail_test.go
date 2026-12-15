package resources

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

// TestThumbnail checks that a picture is scaled once for the grid, again
// after it changes, served as it is when Go cannot read it, and that the
// thumbnails go with their file and their resource.
func TestThumbnail(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	r, err := f.s.Create(ctx, f.admin, Details{Title: "畫冊", Category: Book})
	if err != nil {
		t.Fatal(err)
	}
	f.upload(t, f.admin, r.ID, "01.jpg", string(jpegOf(t, 1600, 1200)))
	f.upload(t, f.admin, r.ID, "02.webp", "RIFF....WEBP")
	f.upload(t, f.admin, r.ID, "說明.txt", "hi")
	if r, err = f.s.Get(ctx, f.admin, r.ID); err != nil {
		t.Fatal(err)
	}
	jpg, webp, txt := r.Files[0], r.Files[1], r.Files[2]

	thumb, typ, err := f.s.Scaled(ctx, r, jpg.ID, Thumb)
	if err != nil || typ != "image/jpeg" || widthOf(t, thumb) != Thumb.width {
		t.Fatalf("thumbnail %q %q %v", thumb, typ, err)
	}
	made, _ := os.Stat(thumb)
	if again, _, _ := f.s.Scaled(ctx, r, jpg.ID, Thumb); again != thumb {
		t.Errorf("second ask %q", again)
	}
	if fi, _ := os.Stat(thumb); !fi.ModTime().Equal(made.ModTime()) {
		t.Error("thumbnail made again for an unchanged picture")
	}
	// For the viewer, a picture no wider than a screen is shown as it is,
	// and a wider one is scaled.
	if path, _, err := f.s.Scaled(ctx, r, jpg.ID, Screen); err != nil || path != mustPath(t, f, r, jpg.ID) {
		t.Errorf("screen size of a small picture %q %v", path, err)
	}
	f.upload(t, f.admin, r.ID, "00.jpg", string(jpegOf(t, 3000, 2000)))
	if r, err = f.s.Get(ctx, f.admin, r.ID); err != nil {
		t.Fatal(err)
	}
	if path, _, err := f.s.Scaled(ctx, r, r.Files[0].ID, Screen); err != nil || widthOf(t, path) != Screen.width {
		t.Errorf("screen size of a large picture %q %v", path, err)
	}
	if err := f.s.RemoveFile(ctx, f.admin, r.ID, r.Files[0].ID); err != nil {
		t.Fatal(err)
	}
	if r, err = f.s.Get(ctx, f.admin, r.ID); err != nil {
		t.Fatal(err)
	}

	// The picture uploaded again, wider: its thumbnail follows.
	src, _, _ := f.s.FilePath(ctx, r, jpg.ID)
	if err := os.WriteFile(src, jpegOf(t, 300, 200), 0o644); err != nil {
		t.Fatal(err)
	}
	later := made.ModTime().Add(time.Second)
	if err := os.Chtimes(src, later, later); err != nil {
		t.Fatal(err)
	}
	if thumb, _, err = f.s.Scaled(ctx, r, jpg.ID, Thumb); err != nil || widthOf(t, thumb) != 300 {
		t.Errorf("thumbnail not made again: %v", err)
	}

	// A picture with transparency scales to a PNG, which keeps it.
	f.upload(t, f.admin, r.ID, "04.png", string(clearPNGOf(t, 1600, 300)))
	if r, err = f.s.Get(ctx, f.admin, r.ID); err != nil {
		t.Fatal(err)
	}
	clearPic := r.Files[2] // by name: 01.jpg, 02.webp, 04.png, 說明.txt
	if clearPic.Name != "04.png" {
		t.Fatalf("files %+v", r.Files)
	}
	if thumb, typ, err := f.s.Scaled(ctx, r, clearPic.ID, Thumb); err != nil || typ != "image/png" || widthOf(t, thumb) != Thumb.width {
		t.Errorf("transparent thumbnail %q %q %v", thumb, typ, err)
	}

	if path, typ, err := f.s.Scaled(ctx, r, webp.ID, Thumb); err != nil || path != mustPath(t, f, r, webp.ID) || typ != "image/webp" {
		t.Errorf("webp thumbnail %q %q %v", path, typ, err)
	}
	if _, _, err := f.s.Scaled(ctx, r, txt.ID, Thumb); !errors.Is(err, ErrFileNotFound) {
		t.Errorf("text thumbnail: %v", err)
	}
	// A picture that will not scale is marked, and not read again.
	f.upload(t, f.admin, r.ID, "03.jpg", "not a picture")
	if r, err = f.s.Get(ctx, f.admin, r.ID); err != nil {
		t.Fatal(err)
	}
	bad := r.Files[2]
	if path, typ, err := f.s.Scaled(ctx, r, bad.ID, Thumb); err != nil || path != mustPath(t, f, r, bad.ID) || typ != "image/jpeg" {
		t.Errorf("unreadable picture %q %q %v", path, typ, err)
	}
	if !exists(f.s.asIsPath(r.ID, bad.ID, Thumb)) {
		t.Error("unreadable picture not marked")
	}

	if err := f.s.RemoveFile(ctx, f.admin, r.ID, jpg.ID); err != nil {
		t.Fatal(err)
	}
	if exists(thumb) {
		t.Error("thumbnail kept after its file was removed")
	}
	if _, _, err := f.s.Scaled(ctx, r, webp.ID, Thumb); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Delete(ctx, f.admin, r.ID); err != nil {
		t.Fatal(err)
	}
	if exists(f.s.thumbDir(r.ID)) {
		t.Error("thumbnails kept after the resource was deleted")
	}
}

func mustPath(t *testing.T, f *fixture, r *Resource, fileID int64) string {
	t.Helper()
	p, _, err := f.s.FilePath(context.Background(), r, fileID)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
