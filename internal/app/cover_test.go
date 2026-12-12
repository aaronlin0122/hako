package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"testing"

	_ "image/jpeg"
)

// TestResourceCoverSizes checks that an uploaded cover is scaled to fit the
// page and that cards get a smaller copy.
func TestResourceCoverSizes(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	w := admin.do("POST", "/api/resources", map[string]any{"title": "封面", "category": "book", "description": "", "note": "", "r18": false})
	expect(t, w, http.StatusCreated)
	base := fmt.Sprintf("/api/resources/%d/cover", decode[struct{ ID int64 }](t, w).ID)
	expect(t, admin.do("GET", base, nil), http.StatusNotFound)

	img := image.NewRGBA(image.Rect(0, 0, 1600, 900))
	for y := range 900 {
		for x := range 1600 {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), uint8(x ^ y), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	expect(t, admin.do("PUT", base, rawBody(buf.String())), http.StatusNoContent)

	width := func(query string) int {
		t.Helper()
		w := admin.do("GET", base+query, nil)
		expect(t, w, http.StatusOK)
		cfg, format, err := image.DecodeConfig(w.Body)
		if err != nil || format != "jpeg" {
			t.Fatalf("cover%s: %s %v", query, format, err)
		}
		return cfg.Width
	}
	if got := width(""); got != 1200 {
		t.Errorf("full cover %d wide, want 1200", got)
	}
	if got := width("?size=small"); got != 600 {
		t.Errorf("small cover %d wide, want 600", got)
	}
	expect(t, admin.do("GET", base+"?size=huge", nil), http.StatusUnprocessableEntity)
}
