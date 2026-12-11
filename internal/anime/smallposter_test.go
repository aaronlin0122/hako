package anime

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/atomicfile"
)

func writePoster(t *testing.T, path string, width, height int, c color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := atomicfile.Write(path, buf.Bytes()); err != nil {
		t.Fatal(err)
	}
}

func TestSmallPoster(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.db.Exec(`INSERT INTO works (id, title, folder, has_poster, created_at, updated_at)
		VALUES (7, '作品', '作品', 1, 0, 0)`); err != nil {
		t.Fatal(err)
	}
	read := func(path string) (image.Image, color.Color) {
		t.Helper()
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		img, err := jpeg.Decode(file)
		if err != nil {
			t.Fatal(err)
		}
		return img, img.At(img.Bounds().Dx()/2, img.Bounds().Dy()/2)
	}

	writePoster(t, f.svc.posterPath(7), 780, 1170, color.RGBA{200, 40, 40, 255})
	small, err := f.svc.SmallPosterFile(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	img, c := read(small)
	if img.Bounds().Dx() != smallPosterWidth || img.Bounds().Dy() != 600 {
		t.Fatalf("small poster is %v", img.Bounds())
	}
	if r, _, _, _ := c.RGBA(); r>>8 < 180 {
		t.Errorf("small poster lost its colour: %v", c)
	}

	// A new poster makes a new small one.
	later := time.Now().Add(time.Minute)
	writePoster(t, f.svc.posterPath(7), 780, 1170, color.RGBA{40, 40, 200, 255})
	if err := os.Chtimes(f.svc.posterPath(7), later, later); err != nil {
		t.Fatal(err)
	}
	small, err = f.svc.SmallPosterFile(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if _, c := read(small); func() bool { _, _, b, _ := c.RGBA(); return b>>8 < 180 }() {
		t.Errorf("small poster kept the old image: %v", c)
	}

	// A poster narrower than a small one is used as it is.
	writePoster(t, f.svc.posterPath(7), 300, 450, color.RGBA{40, 200, 40, 255})
	if err := os.Chtimes(f.svc.posterPath(7), later.Add(time.Minute), later.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got, err := f.svc.SmallPosterFile(ctx, 7); err != nil || got != f.svc.posterPath(7) {
		t.Errorf("narrow poster: %q %v", got, err)
	}

	if _, err := f.svc.SmallPosterFile(ctx, 8); err != ErrWorkNotFound {
		t.Errorf("unknown work: %v", err)
	}
}
