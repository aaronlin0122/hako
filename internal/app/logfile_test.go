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

func TestLogFileKeepsWritingWhenItCannotSetAside(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hako.log")
	if err := os.WriteFile(path+".1", []byte("older\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Nothing can move onto a folder that holds something.
	if err := os.MkdirAll(filepath.Join(path+".old", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	l, err := openLog(path, 20)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, line := range []string{"one 123456789\n", "two 123456789\n", "three 1234567\n"} {
		if _, err := l.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(path)
	if string(b) != "one 123456789\ntwo 123456789\nthree 1234567\n" {
		t.Fatalf("current: %q", b)
	}
	if b, _ := os.ReadFile(path + ".1"); string(b) != "older\n" {
		t.Fatalf("older log lost: %q", b)
	}
	// Each failed try starts the count again, so the next waits for
	// another limit's worth.
	if l.size != int64(len("three 1234567\n")) {
		t.Fatalf("size after failed set-aside: %d", l.size)
	}
}

func TestScrubKeysBlanksOldTMDBKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hako.log")
	leaked := `level=WARN msg="tmdb" err="Get \"https://api.themoviedb.org/3/search/tv?api_key=abc123&query=x\": dial tcp: timeout"` + "\n"
	clean := "level=INFO msg=started\n"
	if err := os.WriteFile(path, []byte(leaked), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".1", []byte(clean), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := scrubKeys(path); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := `level=WARN msg="tmdb" err="Get \"https://api.themoviedb.org/3/search/tv?api_key=REDACTED&query=x\": dial tcp: timeout"` + "\n"
	if string(got) != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	if got, _ := os.ReadFile(path + ".1"); string(got) != clean {
		t.Errorf("clean log changed to %q", got)
	}
}
