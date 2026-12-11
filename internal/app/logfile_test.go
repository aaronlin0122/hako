package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLogFileSetsAsideAtItsLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hako.log")
	if err := os.WriteFile(path, []byte("from before\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := openLog(path, 40)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, line := range []string{"one 123456789\n", "two 123456789\n", "three 1234567\n", "four 12345678\n"} {
		if _, err := l.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	// 12 + 14 + 14 = 40 fits; the third line would pass 40, so all before
	// it is set aside.
	if got := read(path + ".1"); got != "from before\none 123456789\ntwo 123456789\n" {
		t.Fatalf("set aside: %q", got)
	}
	if got := read(path); got != "three 1234567\nfour 12345678\n" {
		t.Fatalf("current: %q", got)
	}
	// Setting aside again replaces the older file.
	if _, err := l.Write([]byte("five 12345678\n")); err != nil {
		t.Fatal(err)
	}
	if got := read(path + ".1"); got != "three 1234567\nfour 12345678\n" {
		t.Fatalf("set aside again: %q", got)
	}
	if got := read(path); got != "five 12345678\n" {
		t.Fatalf("current again: %q", got)
	}
}
