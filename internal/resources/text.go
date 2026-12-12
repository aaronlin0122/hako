package resources

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"

	"github.com/aaronlin0122/hako/internal/hant"
)

// TextPart is how much of a text file the page reads at a time: a long
// novel comes in parts as it is read, and a log of gigabytes never whole.
const TextPart = 1 << 20

// TextParts is how many parts of a file the page reads at most.
const TextParts = 64

// charsets are the encodings the page reads text files in, by the names
// browsers know them by. None keeps state from one character to the next,
// so decoding can start at any character.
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

// ReadText reads part n of the text file at path, from 0, in charset, one
// the page names, as UTF-8; with traditional, its Simplified Chinese is in
// Traditional characters, and lines of Japanese stay as they are. A part
// holds the characters that start in its TextPart bytes, so no character
// is cut in two. Past the end of the file, or TextParts, it is empty.
func ReadText(path, charset string, n int, traditional bool) (string, error) {
	enc, ok := charsets[charset]
	if !ok {
		return "", fmt.Errorf("unknown charset %q", charset)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	from, to := int64(n)*TextPart, min(int64(n+1)*TextPart, fi.Size())
	if from >= to || n >= TextParts {
		return "", nil
	}
	dec := enc.NewDecoder()
	start := int64(0)
	if from > 0 {
		// Only reading from the start tells where a character of Big5 or
		// GBK begins.
		if start, err = charStart(f, dec, from); err != nil {
			return "", err
		}
	}
	raw := make([]byte, to-start)
	if _, err := f.ReadAt(raw, start); err != nil {
		return "", err
	}
	if start == 0 {
		raw = bytes.TrimPrefix(raw, boms[charset])
	}
	end := to == fi.Size()
	dec.Reset()
	text, err := decode(dec, raw, end)
	if err != nil {
		return "", err
	}
	s := string(text)
	if end {
		// The file itself was cut short.
		s = strings.TrimRight(s, "�")
	}
	if traditional {
		s = hant.ConvertLines(s)
	}
	return s, nil
}

// charStart is where the character holding byte at of r begins, decoding r
// from its start a block at a time.
func charStart(r io.Reader, dec transform.Transformer, at int64) (int64, error) {
	src := make([]byte, 0, 64<<10)
	dst := make([]byte, 256<<10)
	var done int64 // bytes decoded
	left := at     // bytes not yet read
	for {
		if room := int64(cap(src) - len(src)); left > 0 && room > 0 {
			m, err := io.ReadFull(r, src[len(src):len(src)+int(min(room, left))])
			src = src[:len(src)+m]
			left -= int64(m)
			if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
				left = 0
			} else if err != nil {
				return 0, err
			}
		}
		_, nSrc, err := dec.Transform(dst, src, false)
		done += int64(nSrc)
		src = append(src[:0], src[nSrc:]...)
		switch {
		case errors.Is(err, transform.ErrShortDst):
		case err == nil, errors.Is(err, transform.ErrShortSrc):
			if left == 0 {
				// What is left is the start of a character cut at at.
				return done, nil
			}
		default:
			return 0, err
		}
	}
}

// decode decodes src whole; unless end, a character cut off at its end is
// left out.
func decode(dec transform.Transformer, src []byte, end bool) ([]byte, error) {
	out := make([]byte, 0, len(src)*3/2+16)
	for {
		nDst, nSrc, err := dec.Transform(out[len(out):cap(out)], src, end)
		out = out[:len(out)+nDst]
		src = src[nSrc:]
		switch {
		case errors.Is(err, transform.ErrShortDst):
			out = slices.Grow(out, len(src)*3+16)
		case err == nil, errors.Is(err, transform.ErrShortSrc):
			return out, nil
		default:
			return nil, err
		}
	}
}
