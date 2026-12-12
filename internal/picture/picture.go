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
	if err != nil {
		return nil, false
	}
	limit := maxPixels
	switch cfg.ColorModel {
	case color.RGBA64Model, color.NRGBA64Model, color.Gray16Model:
		limit /= 2 // 16 bits a channel: twice the memory a pixel
	}
	if cfg.Width*cfg.Height > limit {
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
	if y, ok := img.(*image.YCbCr); ok {
		return scaleYCbCr(y, width)
	}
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

// scaleYCbCr is scale for a JPEG as decoded, reading its planes directly:
// several times faster than through At for a scan of tens of megapixels.
// Averaging Y, Cb and Cr and converting once gives the same colour as
// averaging after converting, the conversion being linear.
func scaleYCbCr(img *image.YCbCr, width int) image.Image {
	b := img.Rect
	height := max(1, b.Dy()*width/b.Dx())
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		y0, y1 := b.Min.Y+y*b.Dy()/height, b.Min.Y+(y+1)*b.Dy()/height
		for x := range width {
			x0, x1 := b.Min.X+x*b.Dx()/width, b.Min.X+(x+1)*b.Dx()/width
			var sy, scb, scr, n uint64
			for py := y0; py < max(y1, y0+1); py++ {
				for px := x0; px < max(x1, x0+1); px++ {
					c := img.COffset(px, py)
					sy += uint64(img.Y[img.YOffset(px, py)])
					scb += uint64(img.Cb[c])
					scr += uint64(img.Cr[c])
					n++
				}
			}
			r, g, bl := color.YCbCrToRGB(uint8(sy/n), uint8(scb/n), uint8(scr/n))
			out.SetRGBA(x, y, color.RGBA{r, g, bl, 0xff})
		}
	}
	return out
}
