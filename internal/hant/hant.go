// Package hant writes Simplified Chinese in Traditional characters as
// Taiwan writes them, the way OpenCC's s2tw does: the longest phrase of
// STPhrases wins (这里 → 這裡, 头发 → 頭髮), other characters go by
// STCharacters, and TWVariants then picks Taiwan's forms (爲 → 為).
//
// The tables are OpenCC's (Apache-2.0, see LICENSE.OpenCC), from
// https://github.com/BYVoid/OpenCC.
package hant

import (
	_ "embed"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

var (
	//go:embed STPhrases.txt
	stPhrases string
	//go:embed STCharacters.txt
	stCharacters string
	//go:embed TWVariants.txt
	twVariants string
)

type tables struct {
	phrases map[string]string
	// longest is, by a phrase's first character, the characters in the
	// longest phrase it starts.
	longest map[rune]int
	chars   map[rune]string
	// variants maps OpenCC's Traditional characters to Taiwan's.
	variants map[rune]rune
}

var load = sync.OnceValue(func() *tables {
	t := &tables{
		phrases:  make(map[string]string, 50000),
		longest:  make(map[rune]int, 4000),
		chars:    make(map[rune]string, 4000),
		variants: map[rune]rune{},
	}
	each(stPhrases, func(from, to string) {
		t.phrases[from] = to
		first, _ := utf8.DecodeRuneInString(from)
		t.longest[first] = max(t.longest[first], utf8.RuneCountInString(from))
	})
	each(stCharacters, func(from, to string) {
		if r, n := utf8.DecodeRuneInString(from); n == len(from) {
			t.chars[r] = to
		}
	})
	each(twVariants, func(from, to string) {
		r, n := utf8.DecodeRuneInString(from)
		v, m := utf8.DecodeRuneInString(to)
		if n == len(from) && m == len(to) {
			t.variants[r] = v
		}
	})
	return t
})

// each calls f with every key of an OpenCC table and its first value.
func each(table string, f func(from, to string)) {
	for line := range strings.Lines(table) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		from, to, ok := strings.Cut(strings.TrimRight(line, "\r\n"), "\t")
		to, _, _ = strings.Cut(to, " ")
		if ok && from != "" && to != "" {
			f(from, to)
		}
	}
}

// Convert returns s with its Simplified Chinese in Traditional characters.
// Text that is already Traditional stays as it is, and so does anything
// that is not Chinese.
func Convert(s string) string {
	t := load()
	rs := []rune(s)
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(rs); {
		r := rs[i]
		if !unicode.Is(unicode.Han, r) {
			b.WriteRune(r)
			i++
			continue
		}
		n := min(t.longest[r], len(rs)-i)
		for ; n > 1; n-- {
			if to, ok := t.phrases[string(rs[i:i+n])]; ok {
				t.writeTW(&b, to)
				break
			}
		}
		if n <= 1 {
			if to, ok := t.chars[r]; ok {
				t.writeTW(&b, to)
			} else {
				b.WriteRune(t.tw(r))
			}
			n = 1
		}
		i += n
	}
	return b.String()
}

func (t *tables) writeTW(b *strings.Builder, s string) {
	for _, r := range s {
		b.WriteRune(t.tw(r))
	}
}

func (t *tables) tw(r rune) rune {
	if v, ok := t.variants[r]; ok {
		return v
	}
	return r
}

// ConvertLines is Convert line by line, leaving the lines with kana in them
// as they are: Japanese also writes 会 and 学, which are not Simplified
// there. A summary that goes on with its Japanese original keeps it.
func ConvertLines(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for line := range strings.Lines(s) {
		if HasKana(line) {
			b.WriteString(line)
		} else {
			b.WriteString(Convert(line))
		}
	}
	return b.String()
}

// HasKana reports whether s has hiragana or katakana in it, as Japanese does.
func HasKana(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana) }) >= 0
}
