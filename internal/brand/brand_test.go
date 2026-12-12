package brand

import "testing"

func TestMark(t *testing.T) {
	img := Mark(64, Ink)
	if a := img.RGBAAt(0, 0).A; a != 0 {
		t.Errorf("corner alpha = %d, want 0: the corners are rounded", a)
	}
	if c := img.RGBAAt(32, 32); c.R != 255 || c.A != 255 {
		t.Errorf("centre = %v, want white: the hexagon is there", c)
	}
	if c := img.RGBAAt(32, 6); c != Ink {
		t.Errorf("top middle = %v, want the square's colour", c)
	}
}
