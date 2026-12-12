package hant

import "testing"

func TestConvert(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"学生会也有洞！", "學生會也有洞！"},
		{"葬送的芙莉莲", "葬送的芙莉蓮"},
		// Phrases pick between the Traditional forms of one character.
		{"头发", "頭髮"},
		{"出发", "出發"},
		{"然后", "然後"},
		{"这里", "這裡"},
		// Taiwan's forms over OpenCC's own.
		{"为了", "為了"},
		{"看着", "看著"},
		// Japanese and Latin letters stay.
		{"神話戦域のグラフィクス", "神話戦域のグラフィクス"},
		{"Party Stream !! 第2话", "Party Stream !! 第2話"},
		{"", ""},
		// Already Traditional.
		{"學生會也有洞", "學生會也有洞"},
	} {
		if got := Convert(c.in); got != c.want {
			t.Errorf("Convert(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestConvertLines(t *testing.T) {
	in := "来周的会议\n来週の会議に出る。\n学校"
	if got, want := ConvertLines(in), "來周的會議\n来週の会議に出る。\n學校"; got != want {
		t.Errorf("ConvertLines = %q, want %q", got, want)
	}
}
