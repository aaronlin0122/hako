package anime

import "testing"

func TestParseEpisode(t *testing.T) {
	cases := []struct {
		name   string
		number float64
		ok     bool
		extra  bool
	}{
		{"[Sakurato] Sousou no Frieren [01][AVC-8bit 1080p AAC][CHT].mp4", 1, true, false},
		{"[LoliHouse] Sousou no Frieren - 05 [WebRip 1080p HEVC-10bit AAC][简繁内封字幕].mkv", 5, true, false},
		{"[Nekomoe kissaten][Sousou no Frieren][12.5][1080p][JPTC].mp4", 12.5, true, false},
		{"Sousou no Frieren S01E07 1080p.mkv", 7, true, false},
		{"葬送的芙莉蓮 第08話.mp4", 8, true, false},
		{"葬送的芙莉蓮 第 9 集.mp4", 9, true, false},
		{"Frieren EP10.mp4", 10, true, false},
		{"Frieren E11v2.mp4", 11, true, false},
		{"[ANi] 葬送的芙莉蓮 - 12 [1080P][Baha][WEB-DL][AAC AVC][CHT].mp4", 12, true, false},
		{"[VCB-Studio] Sousou no Frieren [13][Ma10p_1080p][x265_flac].mkv", 13, true, false},
		{"[DBD-Raws][Frieren][14v2][1080P][BDRip][HEVC-10bit][FLAC].mkv", 14, true, false},
		{"[Group] Frieren [28 END][1080p].mp4", 28, true, false},
		{"frieren.03.1080p.x264.aac.mp4", 3, true, false},
		{"[OP-Subs] Frieren - 04.mp4", 4, true, false},
		{"[Group] Frieren [NCOP][1080p].mkv", 0, false, true},
		{"[Group] Frieren NCED2.mkv", 0, false, true},
		{"[Group] Frieren - OP01.mkv", 0, false, true},
		{"[Group] Frieren [Menu01].mkv", 0, false, true},
		{"[Group] Frieren - PV.mp4", 0, false, true},
		{"[Group] SPY×FAMILY - 03.mp4", 3, true, false},
		{"Frieren 1080p.mp4", 0, false, false},
		{"Title.S01E05.1080p.WEB-DL.mkv", 5, true, false},
		{"Title.S01E12.2160p.mkv", 12, true, false},
		{"Title S01E1000.mkv", 1000, true, false},
		{"Title 2 05.mkv", 5, true, false},
		{"Mob Psycho 100 05.mkv", 5, true, false},
		{"Title Vol.02 05.mkv", 5, true, false},
		{"Title 03 - Subtitle with 2 words.mkv", 3, true, false},
		{"葬送的芙莉蓮 第五話.mp4", 5, true, false},
		{"葬送的芙莉蓮 第二十三話.mp4", 23, true, false},
		{"葬送的芙莉蓮 第十話.mp4", 10, true, false},
		{"[Group] Title OVA 02.mkv", 0, false, true},
	}
	for _, c := range cases {
		n, ok, extra := ParseEpisode(c.name, false)
		if n != c.number || ok != c.ok || extra != c.extra {
			t.Errorf("%s: got (%v, %v, %v), want (%v, %v, %v)", c.name, n, ok, extra, c.number, c.ok, c.extra)
		}
	}
}

func TestOVAAndVersion(t *testing.T) {
	if n, ok, extra := ParseEpisode("[Group] Title OVA 02.mkv", true); n != 2 || !ok || extra {
		t.Errorf("OVA episode: %v %v %v", n, ok, extra)
	}
	if _, _, extra := ParseEpisode("[Group] Title NCOP.mkv", true); !extra {
		t.Error("an OVA's opening is still an extra")
	}
	if Version("Title - 05v2 [1080p].mkv") != 2 || Version("Title - 05 [1080p].mkv") != 1 {
		t.Error("versions")
	}
}

func TestNames(t *testing.T) {
	if got := FolderName("Re:從零開始的異世界生活", "2016-04-04"); got != "Re：從零開始的異世界生活 (2016)" {
		t.Errorf("FolderName = %q", got)
	}
	if got := FolderName("  ...  ", ""); got != "未命名" {
		t.Errorf("FolderName(dots) = %q", got)
	}
	if got := EpisodeBase("葬送的芙莉蓮", 5); got != "葬送的芙莉蓮 - S01E05" {
		t.Errorf("EpisodeBase = %q", got)
	}
	if got := EpisodeBase("A/B", 12.5); got != "A／B - S01E12.5" {
		t.Errorf("EpisodeBase = %q", got)
	}
}
