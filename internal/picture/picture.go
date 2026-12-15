// Package picture scales images down for the web, with the standard
// library alone.
package picture

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png" // posters and covers come as PNG too
	"io"
)

// maxPixels is the largest picture Shrink decodes: a 50-megapixel scan,
// some 200 MB once decoded.
const maxPixels = 50_000_000

// maxScans is the most scans Shrink decodes a JPEG of: a progressive one
// from a camera or an editor has about ten.
const maxScans = 64

// Huge reports whether the picture r begins claims more pixels than any
// browser should be asked to show: a few kilobytes can claim 60000 square.
func Huge(r io.Reader) bool {
	cfg, _, err := image.DecodeConfig(r)
	return err == nil && int64(cfg.Width)*int64(cfg.Height) > 4*maxPixels
}

// decoding holds a place for each picture being decoded: a few hundred
// kilobytes can claim maxPixels, and friends can send covers in parallel.
var decoding = make(chan struct{}, 2)

// Shrink returns data at most width pixels wide, and true, when it is a JPEG
// or PNG wider than that or larger than maxBytes: as a JPEG, or as a PNG
// when it has transparency, which a JPEG would lose (such a picture is
// shrunk only when too wide, PNG being no smaller at the same size).
// Otherwise, as for an image it cannot read or one too large to decode
// safely, it returns false.
// A wait for a place to decode ends with ctx, as when the one asking goes.
func Shrink(ctx context.Context, data []byte, width, maxBytes int) ([]byte, bool) {
	// A few kilobytes of PNG can claim to be 60000 pixels square; decoding it
	// would take gigabytes.
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	// Only these: other decoders the program registered (TIFF, BMP, for
	// comics) have no business with a file named .jpg.
	if err != nil || format != "jpeg" && format != "png" {
		return nil, false
	}
	limit := maxPixels
	switch cfg.ColorModel {
	case color.RGBA64Model, color.NRGBA64Model, color.Gray16Model:
		limit /= 2 // 16 bits a channel: twice the memory a pixel
	case color.CMYKModel:
		limit /= 4 // four channels, each kept whole while decoding
	}
	if format == "jpeg" {
		// A progressive JPEG keeps every coefficient until its last scan,
		// and each scan, a few bytes when empty, walks the whole picture:
		// a small file of thousands takes the decoder hours. A marker of
		// a scan cannot appear inside one's coded data, so counting its
		// bytes counts the scans (and those of an embedded thumbnail).
		if bytes.Contains(data, []byte{0xFF, 0xC2}) {
			limit /= 2
		}
		if bytes.Count(data, []byte{0xFF, 0xDA}) > maxScans {
			return nil, false
		}
	}
	if cfg.Width*cfg.Height > limit {
		return nil, false
	}
	select {
	case decoding <- struct{}{}:
	case <-ctx.Done():
		return nil, false
	}
	defer func() { <-decoding }()
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false
	}
	o, ok := img.(interface{ Opaque() bool })
	seeThrough := ok && !o.Opaque()
	if img.Bounds().Dx() <= width && (seeThrough || len(data) <= maxBytes) {
		return nil, false
	}
	if img.Bounds().Dx() > width {
		img = scale(img, width)
	}
	var buf bytes.Buffer
	if seeThrough {
		err = png.Encode(&buf, img)
	} else {
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 82})
	}
	if err != nil {
		return nil, false
	}
	return buf.Bytes(), true
}

// scale shrinks img to width pixels wide, keeping its shape, each pixel the
// average of the source pixels it covers. Colours are averaged as
// premultiplied by their alpha, so a clear pixel adds no colour of its own.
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
			var r, g, bl, a, n uint64
			for sy := y0; sy < max(y1, y0+1); sy++ {
				for sx := x0; sx < max(x1, x0+1); sx++ {
					cr, cg, cb, ca := img.At(sx, sy).RGBA()
					r, g, bl, a, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), a+uint64(ca), n+1
				}
			}
			out.SetRGBA(x, y, color.RGBA{uint8(r / n >> 8), uint8(g / n >> 8), uint8(bl / n >> 8), uint8(a / n >> 8)})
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
