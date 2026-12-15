package anime

import (
	"slices"
	"testing"
)

// TestMatchSubtitlesAnyCase checks that a subtitle named like its video in
// another case belongs to it, as Windows sees the names, and that one of
// the next half episode does not.
func TestMatchSubtitlesAnyCase(t *testing.T) {
	subs := []string{"/in/EP12.SC.ass", "/in/ep12.5.tc.ass", "/in/ep13.tc.ass"}
	got := matchSubtitles("/in/ep12.mkv", 12, subs, false)
	if !slices.Equal(got, []string{"/in/EP12.SC.ass"}) {
		t.Errorf("got %v, want only EP12.SC.ass", got)
	}
}
