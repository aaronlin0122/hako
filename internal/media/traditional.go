package media

import (
	"os"
	"strings"

	"github.com/aaronlin0122/hako/internal/atomicfile"
	"github.com/aaronlin0122/hako/internal/hant"
)

// TraditionalASS writes the UTF-8 ASS subtitle src to dst with the
// Simplified Chinese of its lines in Traditional characters. Only what is
// said changes: override tags such as {\fn微软雅黑} and the styles name
// fonts, which must stay as the fonts call themselves.
func TraditionalASS(src, dst string) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	var b strings.Builder
	b.Grow(len(raw))
	for line := range strings.Lines(string(raw)) {
		b.WriteString(traditionalLine(line))
	}
	return atomicfile.Write(dst, []byte(b.String()))
}

// traditionalLine converts the text of a Dialogue line, the field after the
// ninth comma, outside its override tags.
func traditionalLine(line string) string {
	if !strings.HasPrefix(line, "Dialogue:") {
		return line
	}
	at := 0
	for range 9 {
		i := strings.IndexByte(line[at:], ',')
		if i < 0 {
			return line
		}
		at += i + 1
	}
	var b strings.Builder
	b.WriteString(line[:at])
	text := line[at:]
	for text != "" {
		open := strings.IndexByte(text, '{')
		if open < 0 {
			b.WriteString(hant.Convert(text))
			break
		}
		b.WriteString(hant.Convert(text[:open]))
		end := strings.IndexByte(text[open:], '}')
		if end < 0 {
			b.WriteString(text[open:])
			break
		}
		b.WriteString(text[open : open+end+1])
		text = text[open+end+1:]
	}
	return b.String()
}
