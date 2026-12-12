package media

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTraditionalASS(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "chs.ass")
	in := "[Script Info]\nTitle: 简体字幕\n\n[V4+ Styles]\nStyle: Default,微软雅黑,48\n\n[Events]\n" +
		"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		"Dialogue: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,{\\fn微软雅黑\\b1}这里{\\b0}是头发，然后\\N出发了\r\n" +
		"Comment: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,这里\n" +
		"Dialogue: 0,0:00:04.00,0:00:05.00,Default,说话人,0,0,0,,没有括号{的标签\n" +
		"Dialogue: 0,0:00:06.00,0:00:07.00,Default,,0,0,0,,明天见\\N{\\fs30}また明日会おう\n"
	if err := os.WriteFile(src, []byte(in), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "cht.ass")
	if err := TraditionalASS(src, dst); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	want := "[Script Info]\nTitle: 简体字幕\n\n[V4+ Styles]\nStyle: Default,微软雅黑,48\n\n[Events]\n" +
		"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		"Dialogue: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,{\\fn微软雅黑\\b1}這裡{\\b0}是頭髮，然後\\N出發了\r\n" +
		"Comment: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,这里\n" +
		"Dialogue: 0,0:00:04.00,0:00:05.00,Default,说话人,0,0,0,,沒有括號{的标签\n" +
		"Dialogue: 0,0:00:06.00,0:00:07.00,Default,,0,0,0,,明天見\\N{\\fs30}また明日会おう\n"
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
