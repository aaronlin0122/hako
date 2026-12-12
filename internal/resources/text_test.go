package resources

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

func TestReadText(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	gbk, err := simplifiedchinese.GBK.NewEncoder().String("第一章 头发\n这里\n来週の会議")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, charset string
		body          []byte
		traditional   bool
		want          string
	}{
		{"gbk.txt", "gbk", []byte(gbk), true, "第一章 頭髮\n這裡\n来週の会議"},
		{"gbk-as-is.txt", "gbk", []byte(gbk), false, "第一章 头发\n这里\n来週の会議"},
		{"utf8.txt", "utf-8", []byte("\xef\xbb\xbf出发了"), true, "出發了"},
		{"utf16.txt", "utf-16le", []byte{0xff, 0xfe, 0xd9, 0x8f, 0x0c, 0x54}, true, "這同"}, // 这同
		// A file cut off partway through 们: the half is left out.
		{"cut.txt", "utf-8", []byte("我们")[:5], false, "我"},
	} {
		got, err := ReadText(write(c.name, c.body), c.charset, 0, c.traditional)
		if err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	if _, err := ReadText(write("x.txt", nil), "latin1", 0, false); err == nil {
		t.Error("an unknown charset is read")
	}

	// A long file in parts, every character in one of them whole, whatever
	// its width: one byte of ASCII first shifts the two-byte characters of
	// Big5 off the parts' edges.
	text := "a" + strings.Repeat("頭髮與出發。", TextPart/6)
	big5, err := traditionalchinese.Big5.NewEncoder().String(text)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ charset, body string }{{"big5", big5}, {"utf-8", text}} {
		p := write("long-"+c.charset+".txt", []byte(c.body))
		var parts []string
		for n := 0; ; n++ {
			part, err := ReadText(p, c.charset, n, false)
			if err != nil {
				t.Fatal(err)
			}
			if part == "" {
				break
			}
			if strings.ContainsRune(part, '�') {
				t.Fatalf("%s part %d has a broken character", c.charset, n)
			}
			parts = append(parts, part)
		}
		if got := strings.Join(parts, ""); got != text || len(parts) < 2 {
			t.Errorf("%s: %d parts, %d of %d bytes", c.charset, len(parts), len(got), len(text))
		}
	}
}
