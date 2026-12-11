package textfold

import "testing"

func TestContains(t *testing.T) {
	for _, c := range []struct {
		name, query string
		want        bool
	}{
		{"葬送的芙莉莲", "芙莉蓮", true},
		{"葬送的芙莉蓮", "芙莉莲", true},
		{"神话战域", "神話", true},
		{"VLC 3.0", "vlc", true},
		{"ＶＬＣ", "vlc", true},
		{"Party Stream !!", "STREAM", true},
		{"学生会也有洞！", "學生會", true},
		{"7-Zip", "rar", false},
		{"anything", "", true},
	} {
		if got := Contains(c.name, c.query); got != c.want {
			t.Errorf("Contains(%q, %q) = %v, want %v", c.name, c.query, got, c.want)
		}
	}
}
