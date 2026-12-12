package resources

import "testing"

func TestPreviewOf(t *testing.T) {
	for name, want := range map[string]Preview{
		"art/01.JPG":    PreviewImage,
		"cover.webp":    PreviewImage,
		"小說.TXT":        PreviewText,
		"ep01.ass":      PreviewText,
		"disc1/01.FLAC": PreviewAudio,
		"track.ape":     PreviewNone,
		"logo.svg":      PreviewNone,
		"page.html":     PreviewNone,
		"a.png.exe":     PreviewNone,
		"README":        PreviewNone,
		"v1.2/README":   PreviewNone,
	} {
		if got, _ := PreviewOf(name); got != want {
			t.Errorf("PreviewOf(%q) = %q, want %q", name, got, want)
		}
	}
	if _, ct := PreviewOf("a.png"); ct != "image/png" {
		t.Errorf("png goes out as %q", ct)
	}
}
