package anime

import (
	"strings"
	"testing"
)

func TestSubtitleChoices(t *testing.T) {
	ids := func(subs []SubtitleTrack) string {
		var b strings.Builder
		for _, s := range subs {
			b.WriteString(s.ID)
			if s.Default {
				b.WriteString("*")
			}
			b.WriteString(" ")
		}
		return strings.TrimSpace(b.String())
	}
	for _, c := range []struct {
		name string
		subs []SubtitleTrack
		want string
	}{
		{"file first", []SubtitleTrack{{ID: "f0"}, {ID: "s2", Script: "traditional"}}, "f0* s2"},
		{"the Traditional file", []SubtitleTrack{{ID: "f0", Script: "simplified"}, {ID: "f1", Script: "traditional"}}, "f0 f1*"},
		{"Simplified alone gains Traditional", []SubtitleTrack{{ID: "s2", Script: "simplified", Default: true}, {ID: "s3"}},
			"s2 s2t* s3"},
		{"a Simplified file", []SubtitleTrack{{ID: "f0", Script: "simplified"}, {ID: "s2"}}, "f0 f0t* s2"},
		{"marked by the video", []SubtitleTrack{{ID: "s2"}, {ID: "s3", Default: true}}, "s2 s3*"},
	} {
		subs := withTraditional(c.subs)
		markDefaultSubtitle(subs)
		if got := ids(subs); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
