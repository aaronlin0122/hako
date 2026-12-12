package place

import "testing"

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{
		"a:b?":       "a：b？",
		" trail. ":   "trail",
		"\x01":       "未命名",
		"CON":        "CON_",
		"con.txt":    "con_.txt",
		"Nul.tar.gz": "Nul_.tar.gz",
		"COM1 .log":  "COM1 _.log",
		"LPT9":       "LPT9_",
		"com².txt":   "com²_.txt",
		"CONOUT$":    "CONOUT$_",
		"console":    "console",
		"COM10.txt":  "COM10.txt",
		"aux-1.txt":  "aux-1.txt",
	} {
		if got := SafeName(in); got != want {
			t.Errorf("SafeName(%q) = %q, want %q", in, got, want)
		}
	}
}
