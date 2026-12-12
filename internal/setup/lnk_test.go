package setup

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

func TestShortcut(t *testing.T) {
	target := `C:\Program Files\hako\hako.exe`
	b := shortcut(target)
	le := binary.LittleEndian
	if le.Uint32(b) != 0x4C || b[4] != 0x01 || b[19] != 0x46 {
		t.Fatalf("header = % x", b[:20])
	}
	if flags := le.Uint32(b[20:]); flags != 0xD6 {
		t.Errorf("flags = %#x, want link info, name, working dir, icon, unicode", flags)
	}

	info := b[76:]
	size := le.Uint32(info)
	if le.Uint32(info[4:]) != 0x24 || le.Uint32(info[8:]) != 1 {
		t.Fatalf("link info header = % x", info[:12])
	}
	ansiAt := le.Uint32(info[16:])
	if got := string(info[ansiAt : ansiAt+uint32(len(target))]); got != target || info[ansiAt+uint32(len(target))] != 0 {
		t.Errorf("local base path = %q", got)
	}
	wideAt := le.Uint32(info[28:])
	var wide []uint16
	for i := wideAt; le.Uint16(info[i:]) != 0; i += 2 {
		wide = append(wide, le.Uint16(info[i:]))
	}
	if got := string(utf16.Decode(wide)); got != target {
		t.Errorf("unicode local base path = %q", got)
	}

	// The strings follow LinkInfo: name, working folder, icon.
	rest := info[size:]
	var got []string
	for range 3 {
		n := int(le.Uint16(rest))
		u := make([]uint16, n)
		for i := range n {
			u[i] = le.Uint16(rest[2+2*i:])
		}
		got = append(got, string(utf16.Decode(u)))
		rest = rest[2+2*n:]
	}
	want := []string{"hako", `C:\Program Files\hako`, target}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("string %d = %q, want %q", i, got[i], want[i])
		}
	}
	if len(rest) != 4 || le.Uint32(rest) != 0 {
		t.Errorf("after the strings: % x, want the empty extra data", rest)
	}
}
