package resources

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestTraditional(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	gbk, err := simplifiedchinese.GBK.NewEncoder().String("第一章 头发\n这里")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, charset string
		body          []byte
		want          string
	}{
		{"gbk.txt", "gbk", []byte(gbk), "第一章 頭髮\n這裡"},
		{"utf8.txt", "utf-8", []byte("\xef\xbb\xbf出发了"), "出發了"},
		{"utf16.txt", "utf-16le", []byte{0xff, 0xfe, 0xd9, 0x8f, 0x0c, 0x54}, "這同"}, // 这同
		// Cut off partway through 们: the half is left out.
		{"cut.txt", "utf-8", []byte("我们")[:5], "我"},
	} {
		got, err := Traditional(write(c.name, c.body), c.charset)
		if err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	if _, err := Traditional(write("x.txt", nil), "latin1"); err == nil {
		t.Error("an unknown charset is read")
	}

	// Only the start of a long file.
	long := write("long.txt", []byte(strings.Repeat("头", TextShown)))
	got, err := Traditional(long, "utf-8")
	if err != nil || got != strings.Repeat("頭", TextShown/3) {
		t.Errorf("long: %d bytes, %v", len(got), err)
	}
}
