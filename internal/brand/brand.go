// Package brand draws hako's mark, the hexagon on a rounded square that the
// web page shows as its logo, for the icons Windows shows: the tray's and
// hako.exe's own.
package brand

import (
	"image"
	"image/color"
)

// Ink is the mark's square while hako runs; Stopped is the tray's when it
// does not. They are the web theme's light primary and destructive.
var (
	Ink     = color.RGBA{0x1a, 0x1a, 0x1c, 0xff}
	Stopped = color.RGBA{0xc4, 0x2b, 0x2b, 0xff}
)

// hexagon is the logo's path in its 24×24 box: M4 7.5 12 3l8 4.5v9L12 21l-8-4.5z.
var hexagon = [][2]float64{{4, 7.5}, {12, 3}, {20, 7.5}, {20, 16.5}, {12, 21}, {4, 16.5}}

// Mark draws the mark size pixels square: a square of bg with rounded
// corners and a white hexagon half its width, as the web logo has them.
// Edges are smoothed by sampling each pixel 4×4 times.
func Mark(size int, bg color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	radius := s * 8 / 28 // rounded-lg on the 28px logo
	const n = 4
	for y := range size {
		for x := range size {
			var inSquare, inHex int
			for sy := range n {
				for sx := range n {
					px := float64(x) + (float64(sx)+0.5)/n
					py := float64(y) + (float64(sy)+0.5)/n
					if !inRounded(px, py, s, radius) {
						continue
					}
					inSquare++
					// The hexagon's 24 box takes the middle half of the square.
					if inPolygon((px-s/4)/(s/2)*24, (py-s/4)/(s/2)*24, hexagon) {
						inHex++
					}
				}
			}
			if inSquare == 0 {
				continue
			}
			mix := func(c uint8) uint8 {
				return uint8((int(c)*(inSquare-inHex) + 255*inHex) / inSquare)
			}
			a := uint8(255 * inSquare / (n * n))
			// Premultiplied, as image.RGBA stores it.
			img.SetRGBA(x, y, color.RGBA{
				uint8(int(mix(bg.R)) * int(a) / 255),
				uint8(int(mix(bg.G)) * int(a) / 255),
				uint8(int(mix(bg.B)) * int(a) / 255),
				a,
			})
		}
	}
	return img
}

// inRounded reports whether (x, y) is inside the s×s square with corners
// of radius r.
func inRounded(x, y, s, r float64) bool {
	cx := min(max(x, r), s-r)
	cy := min(max(y, r), s-r)
	dx, dy := x-cx, y-cy
	return dx*dx+dy*dy <= r*r
}

// inPolygon is the even-odd rule.
func inPolygon(x, y float64, pts [][2]float64) bool {
	in := false
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		xi, yi, xj, yj := pts[i][0], pts[i][1], pts[j][0], pts[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			in = !in
		}
	}
	return in
}
