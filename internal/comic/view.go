package comic

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"

	"golang.org/x/image/draw"

	// The pictures a page can be.
	_ "image/gif"
	_ "image/png"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"

	"github.com/aaronlin0122/hako/internal/atomicfile"
)

// The view of a volume is what the site shows of it: each page as a JPEG
// no larger than a screen needs, so a page read online is not the file
// it was made from.
const (
	viewHeight  = 2000
	viewWidth   = 2800 // a spread across two pages
	viewQuality = 80
	// viewKeep is the largest JPEG page kept as it is when it needs no
	// scaling.
	viewKeep = 1 << 20
	// viewSlack is what a view may take beyond four times its volume's
	// size, for pages that grow when made JPEGs (drawn in few colours).
	viewSlack = 256 << 20
	// maxPixels is the largest page decoded: a 50-megapixel scan.
	maxPixels = 50_000_000
)

// Page is the size of a page of the view, in pixels.
type Page struct {
	Width  int `json:"w"`
	Height int `json:"h"`
}

// manifest is the file in a view's folder listing its pages.
const manifest = "pages.json"

// PagePath is where page i (from 0) of the view in dir is.
func PagePath(dir string, i int) string {
	return filepath.Join(dir, fmt.Sprintf("%d.jpg", i+1))
}

// ReadView returns the pages of the view in dir.
func ReadView(dir string) ([]Page, error) {
	data, err := os.ReadFile(filepath.Join(dir, manifest))
	if err != nil {
		return nil, err
	}
	var pages []Page
	return pages, json.Unmarshal(data, &pages)
}

// newDir is where BuildView makes the view of dir before it takes dir's
// place.
func newDir(dir string) string { return dir + ".new" }

// BuildView makes the view of v in dir, replacing what was there only once
// every page is made, and returns its pages. progress, when not nil, hears
// how many pages are done.
func BuildView(ctx context.Context, v *Volume, dir string, progress func(done, total int)) ([]Page, error) {
	tmp := newDir(dir)
	if err := os.RemoveAll(tmp); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(tmp)
		}
	}()

	type job struct {
		i    int
		data []byte
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	jobs := make(chan job)
	// The view is not let grow much past the volume: pages that compress
	// to nothing in an archive would else fill the data drive.
	limit := viewSlack + 4*sourceSize(v.Path)
	var (
		mu      sync.Mutex
		written int64
		sizes   = map[int]Page{}
		first   error
		wg      sync.WaitGroup
	)
	fail := func(err error) {
		mu.Lock()
		if first == nil {
			first = err
		}
		mu.Unlock()
		cancel()
	}
	workers := max(1, min(4, runtime.NumCPU()/2))
	for range workers {
		wg.Go(func() {
			for j := range jobs {
				out, size, err := viewPageSafely(j.data)
				if err == nil {
					mu.Lock()
					written += int64(len(out))
					over := written > limit
					mu.Unlock()
					if over {
						err = ErrViewTooLarge
					}
				}
				if err == nil {
					err = os.WriteFile(filepath.Join(tmp, fmt.Sprintf("p%d.jpg", j.i)), out, 0o644)
				}
				if err != nil {
					fail(err)
					continue
				}
				// Reported under the lock: progress is not safe to call from
				// two workers at once, and the counts go up in order.
				mu.Lock()
				sizes[j.i] = size
				if progress != nil {
					progress(len(sizes), v.Pages())
				}
				mu.Unlock()
			}
		})
	}
	err := v.Walk(ctx, func(i int, data []byte) error {
		select {
		case jobs <- job{i, data}:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	close(jobs)
	wg.Wait()
	if first != nil {
		return nil, first
	}
	if err != nil {
		return nil, err
	}
	// A PDF's pages with no picture on them are left out; the rest close up.
	order := make([]int, 0, len(sizes))
	for i := range sizes {
		order = append(order, i)
	}
	slices.Sort(order)
	if len(order) == 0 || len(order)*2 < v.Pages() {
		return nil, ErrNotPictures
	}
	pages := make([]Page, len(order))
	for n, i := range order {
		if err := os.Rename(filepath.Join(tmp, fmt.Sprintf("p%d.jpg", i)), PagePath(tmp, n)); err != nil {
			return nil, err
		}
		pages[n] = sizes[i]
	}
	list, _ := json.Marshal(pages)
	if err := atomicfile.Write(filepath.Join(tmp, manifest), list); err != nil {
		return nil, err
	}
	if err := atomicfile.SwapDir(tmp, dir); err != nil {
		return nil, err
	}
	ok = true
	return pages, nil
}

// sourceSize is the size of the volume at p, a file or a folder of
// pictures; what cannot be read counts nothing.
func sourceSize(p string) int64 {
	var n int64
	_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

// viewPage makes a page of the view from a page's file: scaled to fit
// viewWidth by viewHeight, as a JPEG, grey when the page is. A JPEG that
// fits and is small enough is kept as it is.
// viewPageSafely is viewPage on a worker of its own: a decoder that
// panics on a broken picture fails the page, not the whole server.
func viewPageSafely(data []byte) (out []byte, size Page, err error) {
	defer func() {
		if p := recover(); p != nil {
			out, size, err = nil, Page{}, ErrUnreadable
		}
	}()
	return viewPage(data)
}

func viewPage(data []byte) ([]byte, Page, error) {
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, Page{}, ErrUnreadable
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxPixels {
		return nil, Page{}, ErrPageTooLarge
	}
	scale := min(1, float64(viewHeight)/float64(cfg.Height), float64(viewWidth)/float64(cfg.Width))
	// Kept as it is only when its bytes are what such a picture takes:
	// what follows a JPEG's header is not read to see its size, so a small
	// picture padded out would else be written whole.
	if scale == 1 && kind == "jpeg" && len(data) <= min(viewKeep, 2*cfg.Width*cfg.Height) {
		return data, Page{cfg.Width, cfg.Height}, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, Page{}, ErrUnreadable
	}
	b := img.Bounds()
	w, h := max(1, int(float64(b.Dx())*scale+0.5)), max(1, int(float64(b.Dy())*scale+0.5))
	var out draw.Image
	if grey(img) {
		g := image.NewGray(image.Rect(0, 0, w, h))
		draw.Draw(g, g.Bounds(), image.White, image.Point{}, draw.Src)
		out = g
	} else {
		c := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(c, c.Bounds(), image.White, image.Point{}, draw.Src)
		out = c
	}
	// Over white, so a clear part of a picture is paper, not black.
	draw.CatmullRom.Scale(out, out.Bounds(), img, b, draw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: viewQuality}); err != nil {
		return nil, Page{}, err
	}
	return buf.Bytes(), Page{w, h}, nil
}

// grey reports whether a picture is stored without colour.
func grey(img image.Image) bool {
	switch img.ColorModel() {
	case color.GrayModel, color.Gray16Model:
		return true
	}
	return false
}
