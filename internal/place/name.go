package place

import "strings"

var unsafeChars = strings.NewReplacer(
	`<`, "＜", `>`, "＞", `:`, "：", `"`, "＂", `/`, "／", `\`, "＼", `|`, "｜", `?`, "？", `*`, "＊",
)

// SafeName makes s usable as a Windows file or folder name, replacing
// reserved characters with their full-width forms.
func SafeName(s string) string {
	s = unsafeChars.Replace(strings.TrimSpace(s))
	s = strings.Map(func(r rune) rune {
		if r < 32 {
			return -1
		}
		return r
	}, s)
	s = strings.TrimRight(s, ". ")
	if s == "" {
		return "未命名"
	}
	return s
}
