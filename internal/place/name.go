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
	// CON, nul.txt and the like name devices, whatever follows the dot.
	if base, ext, dot := strings.Cut(s, "."); reserved[strings.ToUpper(strings.TrimRight(base, " "))] {
		s = base + "_"
		if dot {
			s += "." + ext
		}
	}
	return s
}

// reserved are the base names Windows keeps for devices.
var reserved = func() map[string]bool {
	m := map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true, "CONIN$": true, "CONOUT$": true}
	// Windows counts the superscript digits as digits here too.
	for _, d := range "0123456789¹²³" {
		m["COM"+string(d)] = true
		m["LPT"+string(d)] = true
	}
	return m
}()
