package resources

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"testing"
)

func jpegOf(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// clearPNGOf is a PNG with transparency, width by height.
func clearPNGOf(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.SetNRGBA(x, y, color.NRGBA{200, 30, 30, uint8(x)})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func widthOf(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Width
}

// TestCoverFromPictures checks that a resource sent without a cover takes
// its first picture a cover accepts, and that a chosen cover is kept.
func TestCoverFromPictures(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	submit := func(cover bool, files map[string]string) *Resource {
		t.Helper()
		r, err := f.s.Create(ctx, f.admin, Details{Title: "原畫集", Category: Book})
		if err != nil {
			t.Fatal(err)
		}
		for name, body := range files {
			f.upload(t, f.admin, r.ID, name, body)
		}
		if cover {
			if err := f.s.SetCover(ctx, f.admin, r.ID, bytes.NewReader(jpegOf(t, 300, 200))); err != nil {
				t.Fatal(err)
			}
		}
		if r, err = f.s.Submit(ctx, f.admin, r.ID); err != nil {
			t.Fatal(err)
		}
		return r
	}
	page := string(jpegOf(t, 400, 600))
	r := submit(false, map[string]string{"說明.txt": "hi", "畫/02.jpg": page, "畫/01.gif": "GIF89a", "畫/10.jpg": "x"})
	if !r.HasCover {
		t.Fatal("no cover taken from the pictures")
	}
	path, err := f.s.CoverFile(r)
	if err != nil {
		t.Fatal(err)
	}
	if w := widthOf(t, path); w != 400 {
		t.Errorf("cover is %d wide, want 02.jpg's 400 (01.gif is not a cover type)", w)
	}
	if r := submit(false, map[string]string{"a.txt": "hi"}); r.HasCover {
		t.Error("cover without any picture")
	}
	r = submit(true, map[string]string{"01.jpg": page})
	if path, err = f.s.CoverFile(r); err != nil || widthOf(t, path) != 300 {
		t.Errorf("chosen cover replaced: %v", err)
	}
	// An import holds the resource it started with; a cover chosen while it
	// ran still stands when it ends.
	r = submit(false, map[string]string{"a.txt": "hi"})
	f.upload(t, f.admin, r.ID, "01.jpg", page)
	if err := f.s.SetCover(ctx, f.admin, r.ID, bytes.NewReader(jpegOf(t, 300, 200))); err != nil {
		t.Fatal(err)
	}
	f.s.coverFromPictures(ctx, r.ID)
	if r, err = f.s.byID(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if path, err = f.s.CoverFile(r); err != nil || widthOf(t, path) != 300 {
		t.Errorf("cover chosen during an import replaced: %v", err)
	}
	// Pictures covers cannot read are tried a few at a time, not all.
	files := map[string]string{"z.jpg": page}
	for i := range coverTries {
		files[fmt.Sprintf("%02d.jpg", i)] = "not a picture"
	}
	if r := submit(false, files); r.HasCover {
		t.Errorf("cover taken past %d unreadable pictures", coverTries)
	}
}

// TestCoverIsScaled checks that a large cover is stored scaled down, that
// cards get a smaller one, and that deleting the resource removes both.
func TestCoverIsScaled(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	r, err := f.s.Create(ctx, f.admin, Details{Title: "畫冊", Category: Book})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetCover(ctx, f.admin, r.ID, bytes.NewReader(jpegOf(t, 2400, 1500))); err != nil {
		t.Fatal(err)
	}
	if r, err = f.s.Get(ctx, f.admin, r.ID); err != nil {
		t.Fatal(err)
	}
	full, err := f.s.CoverFile(r)
	if err != nil {
		t.Fatal(err)
	}
	if w := widthOf(t, full); w != coverWidth {
		t.Errorf("stored cover is %d wide, want %d", w, coverWidth)
	}
	small, err := f.s.SmallCoverFile(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if small == full || widthOf(t, small) != smallCoverWidth {
		t.Errorf("small cover %q", small)
	}
	if err := f.s.Delete(ctx, f.admin, r.ID); err != nil {
		t.Fatal(err)
	}
	if exists(full) || exists(small) {
		t.Error("covers kept after delete")
	}
}
