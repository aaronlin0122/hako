package setup

import (
	"bytes"
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// shortcut encodes a shell link as [MS-SHLLINK] lays it out: a header,
// a LinkInfo naming target as a local path, and the description, working
// folder and icon strings. It leaves out the ID list, which Windows
// builds from LinkInfo when it opens the link.
func shortcut(target string) []byte {
	const (
		hasLinkInfo     = 0x02
		hasName         = 0x04
		hasWorkingDir   = 0x10
		hasIconLocation = 0x40
		isUnicode       = 0x80
	)
	var b bytes.Buffer
	le := func(v any) { binary.Write(&b, binary.LittleEndian, v) }

	le(uint32(0x4C)) // HeaderSize
	b.Write([]byte{0x01, 0x14, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00, 0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46})
	le(uint32(hasLinkInfo | hasName | hasWorkingDir | hasIconLocation | isUnicode))
	le(uint32(0x20)) // FileAttributes: archive
	le([3]uint64{})  // creation, access and write times
	le(uint32(0))    // FileSize
	le(int32(0))     // IconIndex
	le(uint32(1))    // ShowCommand: SW_SHOWNORMAL
	le(uint16(0))    // HotKey
	le([10]byte{})   // reserved

	// LinkInfo, with the optional Unicode offsets (header size 0x24).
	volume := []byte{0x11, 0, 0, 0, 3, 0, 0, 0, 0, 0, 0, 0, 0x10, 0, 0, 0, 0} // size, DRIVE_FIXED, serial, label offset, ""
	ansi := append(ansiBytes(target), 0)
	suffix := []byte{0}
	wide := utf16Bytes(target)
	wideSuffix := []byte{0, 0}
	const headerSize = 0x24
	volumeAt := headerSize
	ansiAt := volumeAt + len(volume)
	suffixAt := ansiAt + len(ansi)
	wideAt := suffixAt + len(suffix)
	wideSuffixAt := wideAt + len(wide)
	size := wideSuffixAt + len(wideSuffix)
	le([]uint32{uint32(size), headerSize, 1, uint32(volumeAt), uint32(ansiAt), 0, uint32(suffixAt),
		uint32(wideAt), uint32(wideSuffixAt)})
	b.Write(volume)
	b.Write(ansi)
	b.Write(suffix)
	b.Write(wide)
	b.Write(wideSuffix)

	// StringData: counted UTF-16, no terminator, in the spec's order.
	for _, s := range []string{"hako", target[:max(strings.LastIndex(target, `\`), 0)], target} {
		u := utf16.Encode([]rune(s))
		le(uint16(len(u)))
		le(u)
	}
	le(uint32(0)) // no extra data blocks
	return b.Bytes()
}

// ansiBytes is s for the ANSI fields, which Windows reads only when the
// Unicode ones are missing: ASCII as is, anything else as "?".
func ansiBytes(s string) []byte {
	var out []byte
	for _, r := range s {
		if r < 0x80 {
			out = append(out, byte(r))
		} else {
			out = append(out, '?')
		}
	}
	return out
}

// utf16Bytes is s in UTF-16LE with a terminating zero.
func utf16Bytes(s string) []byte {
	u := append(utf16.Encode([]rune(s)), 0)
	out := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(out[2*i:], c)
	}
	return out
}
