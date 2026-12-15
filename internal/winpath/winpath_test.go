package winpath

import (
	"strings"
	"testing"
)

func TestExtended(t *testing.T) {
	long := strings.Repeat("長名字", 30)
	for _, c := range []struct{ in, want string }{
		{`D:\動漫\a.mkv`, `D:\動漫\a.mkv`},
		{`D:\` + long, `\\?\D:\` + long},
		{`D:/待整理/` + long, `\\?\D:\待整理\` + long},
		{`\\nas\share\` + long, `\\?\UNC\nas\share\` + long},
		{`\\?\D:\` + long, `\\?\D:\` + long},
		{`D:\a\..\` + long, `D:\a\..\` + long},
		{`relative\` + long, `relative\` + long},
	} {
		if got := Extended(c.in); got != c.want {
			t.Errorf("Extended(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
