package anime

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png" // Bangumi serves some posters as PNG
	"os"
)

// smallPosterWidth fits the widest poster tile at twice its size; only the
// work page shows posters larger.
const smallPosterWidth = 400

// SmallPosterFile returns the work's poster scaled down for tiles and
// lists, a fraction of the full one's bytes. It is made from the full
// poster the first time and whenever that changes; a poster that is small
// already, or cannot be read, is returned as it is.
func (s *Service) SmallPosterFile(ctx context.Context, workID int64) (string, error) {
	full, err := s.PosterFile(ctx, workID)
	if err != nil {
		return "", err
	}
	small := s.smallPosterPath(workID)
	fi, err := os.Stat(full)
	if err != nil {
		return "", ErrWorkNotFound
	}
	if si, err := os.Stat(small); err == nil && !si.ModTime().Before(fi.ModTime()) {
		return small, nil
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return "", err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Dx() <= smallPosterWidth {
		return full, nil
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, shrink(img, smallPosterWidth), &jpeg.Options{Quality: 80}); err != nil {
		return "", err
	}
	if err := writeFileAtomic(small, buf.Bytes()); err != nil {
		return "", err
	}
	return small, nil
}

// shrink scales img down to width pixels wide, keeping its shape, each
// pixel the average of the source pixels it covers.
func shrink(img image.Image, width int) image.Image {
	b := img.Bounds()
	height := max(1, b.Dy()*width/b.Dx())
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		y0, y1 := b.Min.Y+y*b.Dy()/height, b.Min.Y+(y+1)*b.Dy()/height
		for x := range width {
			x0, x1 := b.Min.X+x*b.Dx()/width, b.Min.X+(x+1)*b.Dx()/width
			var r, g, bl, n uint64
			for sy := y0; sy < max(y1, y0+1); sy++ {
				for sx := x0; sx < max(x1, x0+1); sx++ {
					cr, cg, cb, _ := img.At(sx, sy).RGBA()
					r, g, bl, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), n+1
				}
			}
			out.SetRGBA(x, y, color.RGBA{uint8(r / n >> 8), uint8(g / n >> 8), uint8(bl / n >> 8), 0xff})
		}
	}
	return out
}
