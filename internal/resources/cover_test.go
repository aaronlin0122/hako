package resources

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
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

func widthOf(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Width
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
	small, err := f.s.SmallCoverFile(r)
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
