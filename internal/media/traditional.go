package media

import (
	"os"
	"strings"
	"unicode"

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
// ninth comma, outside its override tags. The Japanese of bilingual
// subtitles, a piece of the line with kana in it, stays as it is.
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
	pieces := strings.Split(line[at:], `\N`)
	for i, piece := range pieces {
		if !hasKana(piece) {
			pieces[i] = traditionalText(piece)
		}
	}
	return line[:at] + strings.Join(pieces, `\N`)
}

// traditionalText converts what is outside the override tags of text.
func traditionalText(text string) string {
	var b strings.Builder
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

func hasKana(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana) }) >= 0
}
