package music

import "testing"

func TestTitleOf(t *testing.T) {
	for _, c := range []struct {
		name, title  string
		disc, number int
	}{
		{"01 - 青春コンプレックス.flac", "青春コンプレックス", 0, 1},
		{"2-03 Song.mp3", "Song", 2, 3},
		{"1.Intro.m4a", "Intro", 0, 1},
		{"07_ギターと孤独と蒼い惑星.mp3", "ギターと孤独と蒼い惑星", 0, 7},
		{"1999.mp3", "1999", 0, 0},
		{"ひとりぼっち東京.mp3", "ひとりぼっち東京", 0, 0},
		{"12 .mp3", "12", 0, 0},
	} {
		title, disc, number := titleOf(c.name)
		if title != c.title || disc != c.disc || number != c.number {
			t.Errorf("%s: %q %d %d", c.name, title, disc, number)
		}
	}
}
