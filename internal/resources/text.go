package resources

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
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
	"gbk":       simplifiedchinese.GB18030,
	"shift_jis": japanese.ShiftJIS,
}

// boms are the byte order marks that start a file in a charset.
var boms = map[string][]byte{
	"utf-8":    {0xef, 0xbb, 0xbf},
	"utf-16le": {0xff, 0xfe},
	"utf-16be": {0xfe, 0xff},
}

// readingText holds a place for each part of a text file being read.
var readingText = make(chan struct{}, 4)

// ReadText reads part n of the text file at path, from 0, in charset, one
// the page names, as UTF-8; with traditional, its Simplified Chinese is in
// Traditional characters, and lines of Japanese stay as they are. A part
// holds the characters that start in its TextPart bytes, so no character
// is cut in two. Parts end after a line break where one comes soon, so each
// converts whole lines. Past the end of the file, or TextParts, it is empty.
// Parts are read a few at a time, however many are asked for: each holds
// a part and its conversion in memory. A wait ends with ctx.
func ReadText(ctx context.Context, path, charset string, n int, traditional bool) (string, error) {
	enc, ok := charsets[charset]
	if !ok {
		return "", fmt.Errorf("unknown charset %q", charset)
	}
	select {
	case readingText <- struct{}{}:
		defer func() { <-readingText }()
	case <-ctx.Done():
		return "", ctx.Err()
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
	if n >= TextParts {
		return "", nil
	}
	dec := enc.NewDecoder()
	start, err := partStart(f, fi.Size(), charset, dec, n)
	if err != nil {
		return "", err
	}
	to, err := partStart(f, fi.Size(), charset, dec, n+1)
	if err != nil || start >= to {
		return "", err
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

// lineSearch is how far past a part's TextPart bytes its line may run on.
const lineSearch = 64 << 10

// partStart is where part n of the file f, size bytes long, begins: after
// the first line break from byte n×TextPart on, or failing one nearby, at the
// character holding that byte.
func partStart(f *os.File, size int64, charset string, dec transform.Transformer, n int) (int64, error) {
	at := int64(n) * TextPart
	if n == 0 || at >= size {
		return min(at, size), nil
	}
	// A line feed byte is never part of another character in these
	// charsets; in UTF-16 it is a whole unit.
	unit, lf := 1, []byte{'\n'}
	switch charset {
	case "utf-16le":
		unit, lf = 2, []byte{'\n', 0}
	case "utf-16be":
		unit, lf = 2, []byte{0, '\n'}
	}
	at -= at % int64(unit)
	buf := make([]byte, min(lineSearch, size-at))
	if _, err := f.ReadAt(buf, at); err != nil {
		return 0, err
	}
	for i := 0; i+len(lf) <= len(buf); i += unit {
		if bytes.Equal(buf[i:i+len(lf)], lf) {
			return at + int64(i+len(lf)), nil
		}
	}
	if at+int64(len(buf)) == size {
		// The last line runs to the end: it belongs to the part before.
		return size, nil
	}
	// Only reading from the start tells where a character of Big5, GBK or
	// Shift_JIS begins.
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	dec.Reset()
	return charStart(f, dec, at)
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
