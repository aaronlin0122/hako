package resources

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"

	"github.com/aaronlin0122/hako/internal/hant"
)

// TextShown is how much of a text file the page shows: a long novel,
// without loading a log of gigabytes.
const TextShown = 1 << 20

// charsets are the encodings the page reads text files in, by the names
// browsers know them by.
var charsets = map[string]encoding.Encoding{
	"utf-8":    unicode.UTF8,
	"utf-16le": unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM),
	"utf-16be": unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM),
	"big5":     traditionalchinese.Big5,
	// Browsers read gbk as GB18030, which it is part of.
	"gbk": simplifiedchinese.GB18030,
}

// boms are the byte order marks that start a file in a charset.
var boms = map[string][]byte{
	"utf-8":    {0xef, 0xbb, 0xbf},
	"utf-16le": {0xff, 0xfe},
	"utf-16be": {0xfe, 0xff},
}

// Traditional reads the first TextShown bytes of the text file at path in
// charset, one the page names, and writes its Simplified Chinese in
// Traditional characters; lines of Japanese stay as they are. A character
// cut off at the end is left out.
func Traditional(path, charset string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, TextShown))
	if err != nil {
		return "", err
	}
	enc, ok := charsets[charset]
	if !ok {
		return "", fmt.Errorf("unknown charset %q", charset)
	}
	b = bytes.TrimPrefix(b, boms[charset])
	text, err := enc.NewDecoder().Bytes(b)
	if err != nil {
		return "", err
	}
	return hant.Convert(strings.TrimRight(string(text), "�")), nil
}
