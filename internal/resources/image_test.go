package resources

import "testing"

func TestImageType(t *testing.T) {
	for name, want := range map[string]string{
		"art/01.JPG":  "image/jpeg",
		"cover.webp":  "image/webp",
		"logo.svg":    "",
		"page.html":   "",
		"a.png.exe":   "",
		"README":      "",
		"v1.2/README": "",
	} {
		if got := ImageType(name); got != want {
			t.Errorf("ImageType(%q) = %q, want %q", name, got, want)
		}
	}
}
