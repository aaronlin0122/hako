package place

import "strings"

var unsafeChars = strings.NewReplacer(
	`<`, "＜", `>`, "＞", `:`, "：", `"`, "＂", `/`, "／", `\`, "＼", `|`, "｜", `?`, "？", `*`, "＊",
)

// SafeName makes s usable as a Windows file or folder name, replacing
// reserved characters with their full-width forms. It also drops the
// marks that turn text around, with which "photo\u202egpj.exe" shows as
// "photoexe.jpg" in a list or in Explorer.
func SafeName(s string) string {
	s = unsafeChars.Replace(strings.TrimSpace(s))
	s = strings.Map(func(r rune) rune {
		if r < 32 || turnsText(r) {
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

// turnsText reports whether r is one of Unicode's direction marks and
// overrides.
func turnsText(r rune) bool {
	return r == 0x061c || r == 0x200e || r == 0x200f || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069)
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
