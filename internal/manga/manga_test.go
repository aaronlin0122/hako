package manga

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseVolume(t *testing.T) {
	for name, want := range map[string]float64{
		"進擊的巨人 第03卷.cbz":                  3,
		"[作者] 葬送的芙莉蓮 第 12 巻.zip":          12,
		"ワンピース 105巻":                      105,
		"卷5":                              5,
		"Berserk Vol.07.cbr":              7,
		"Berserk v41.5":                   41.5,
		"Some Series #3.pdf":              3,
		"One Piece 001":                   1,
		"[Group] Title (2019) [1080p] 04": 4,
		"Title Chapter 12.epub":           12,
		"番外篇 第2話":                         2,
	} {
		if got, ok := ParseVolume(name); !ok || got != want {
			t.Errorf("%s: got %v %v, want %v", name, got, ok, want)
		}
	}
	for _, name := range []string{"畫集", "Title (2019)", "Scans 1080", "Cover 0"} {
		if got, ok := ParseVolume(name); ok {
			t.Errorf("%s: got %v, want none", name, got)
		}
	}
}

func TestFolderName(t *testing.T) {
	if got := FolderName("葬送的芙莉蓮", "2020-04-28"); got != "葬送的芙莉蓮 (2020)" {
		t.Error(got)
	}
	if got := FolderName("A/B: C", ""); got == "" || got == "A/B: C" {
		t.Error(got)
	}
}

func TestRarParts(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"Vol 03.part1.rar", "Vol 03.part2.rar", "Old 01.rar", "Old 01.r00", "Whole 02.rar"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range map[string]bool{
		"Vol 03.part1.rar": true, "Vol 03.part2.rar": true, "Old 01.rar": true, "Whole 02.rar": false,
	} {
		if got := rarParts(filepath.Join(dir, name)); got != want {
			t.Errorf("rarParts(%q) = %v, want %v", name, got, want)
		}
	}
}
