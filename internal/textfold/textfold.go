// Package textfold makes names compare the way people expect when they
// search: case, full-width letters and Traditional or Simplified Chinese
// do not matter. Bangumi titles are Simplified and people here type
// Traditional, so 「葬送的芙莉蓮」 finds 「葬送的芙莉莲」.
//
// TSCharacters.txt is OpenCC's character table (Apache-2.0, see
// LICENSE.OpenCC), from https://github.com/BYVoid/OpenCC.
package textfold

import (
	_ "embed"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"
)

//go:embed TSCharacters.txt
var tsCharacters string

// simplified maps each Traditional character to its first Simplified form.
var simplified = sync.OnceValue(func() map[rune]rune {
	m := make(map[rune]rune, 4200)
	for line := range strings.Lines(tsCharacters) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		from, to, ok := strings.Cut(strings.TrimRight(line, "\r\n"), "\t")
		if !ok || utf8.RuneCountInString(from) != 1 {
			continue
		}
		t, _ := utf8.DecodeRuneInString(from)
		s, _ := utf8.DecodeRuneInString(to)
		if s != utf8.RuneError && s != t {
			m[t] = s
		}
	}
	return m
})

// Fold returns s in the form names are compared in.
func Fold(s string) string {
	table := simplified()
	return strings.Map(func(r rune) rune {
		if to, ok := table[r]; ok {
			return to
		}
		return unicode.ToLower(r)
	}, width.Fold.String(s))
}

// Contains reports whether name holds query once both are folded; an empty
// query is in every name.
func Contains(name, query string) bool {
	return strings.Contains(Fold(name), Fold(query))
}
