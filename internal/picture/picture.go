// Package picture scales images down for the web, with the standard
// library alone.
package picture

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png" // posters and covers come as PNG too
)

// maxPixels is the largest picture Shrink decodes: a 50-megapixel scan,
// some 200 MB once decoded.
const maxPixels = 50_000_000

// Shrink returns data as a JPEG at most width pixels wide, and true, when it
// is a JPEG or PNG wider than that or larger than maxBytes. Otherwise, as
// for an image it cannot read or one with transparency, which a JPEG would
// lose, or one too large to decode safely, it returns false.
func Shrink(data []byte, width, maxBytes int) ([]byte, bool) {
	// A few kilobytes of PNG can claim to be 60000 pixels square; decoding it
	// would take gigabytes.
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width*cfg.Height > maxPixels {
		return nil, false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false
	}
	if o, ok := img.(interface{ Opaque() bool }); ok && !o.Opaque() {
		return nil, false
	}
	if img.Bounds().Dx() <= width && len(data) <= maxBytes {
		return nil, false
	}
	if img.Bounds().Dx() > width {
		img = scale(img, width)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 82}); err != nil {
		return nil, false
	}
	return buf.Bytes(), true
}

// scale shrinks img to width pixels wide, keeping its shape, each pixel the
// average of the source pixels it covers.
func scale(img image.Image, width int) image.Image {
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
