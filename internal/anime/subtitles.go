package anime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/media"
)

// SubtitleTrack is a subtitle the player renders: "f<n>" for the n-th
// subtitle file next to the video, "s<n>" for stream n inside it.
type SubtitleTrack struct {
	ID string
	// Number is the track's place among the subtitle files, or among the
	// embedded subtitles, from 1.
	Number   int
	Title    string
	Language string
	// Script is traditional or simplified for a Chinese subtitle whose name
	// or title says so.
	Script string
	// Converted is set on a track made from a Simplified one in Traditional
	// characters; its ID is the other's with a t after it.
	Converted bool
	Default   bool
}

func isASS(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".ass" || ext == ".ssa"
}

var (
	traditionalHint = regexp.MustCompile(`(?i)(^|[^a-z])(tc|cht|big5|zh-?hant|zh-?tw)([^a-z]|$)|繁`)
	simplifiedHint  = regexp.MustCompile(`(?i)(^|[^a-z])(sc|chs|gb|zh-?hans|zh-?cn)([^a-z]|$)|简|簡`)
)

// Script is the writing of a Chinese subtitle: traditional or simplified,
// "" when the name does not say.
func scriptOf(name string) string {
	switch {
	case traditionalHint.MatchString(name):
		return "traditional"
	case simplifiedHint.MatchString(name):
		return "simplified"
	}
	return ""
}

// withTraditional adds, after each Simplified Chinese track, the same in
// Traditional characters, unless a Traditional track is there already.
func withTraditional(subs []SubtitleTrack) []SubtitleTrack {
	if slices.ContainsFunc(subs, func(t SubtitleTrack) bool { return t.Script == "traditional" }) {
		return subs
	}
	var out []SubtitleTrack
	for _, t := range subs {
		out = append(out, t)
		if t.Script == "simplified" {
			t.ID += "t"
			t.Script, t.Converted, t.Default = "traditional", true, false
			out = append(out, t)
		}
	}
	return out
}

// markDefaultSubtitle picks the subtitle shown first: a file next to the
// video, the one in Traditional Chinese if there is one; else Traditional
// Chinese; else the one the video marks; else the first.
func markDefaultSubtitle(subs []SubtitleTrack) {
	if len(subs) == 0 {
		return
	}
	pick := -1
	for i, t := range subs {
		if strings.HasPrefix(t.ID, "f") && (pick < 0 || t.Script == "traditional" && subs[pick].Script != "traditional") {
			pick = i
		}
	}
	for i, t := range subs {
		if pick < 0 && t.Script == "traditional" {
			pick = i
		}
	}
	for i, t := range subs {
		if pick < 0 && t.Default {
			pick = i
		}
	}
	if pick < 0 {
		pick = 0
	}
	for i := range subs {
		subs[i].Default = i == pick
	}
}

// SubtitleFile returns a subtitle as a UTF-8 ASS file, converting it the
// first time. A track id with a t after it is that track in Traditional
// characters.
func (s *Service) SubtitleFile(ctx context.Context, id int64, track string) (string, error) {
	if from, ok := strings.CutSuffix(track, "t"); ok {
		if strings.HasSuffix(from, "t") {
			return "", ErrNoSuchTrack
		}
		src, err := s.SubtitleFile(ctx, id, from)
		if err != nil {
			return "", err
		}
		dst := strings.TrimSuffix(src, ".ass") + "-traditional.ass"
		return dst, s.ensure(ctx, dst, func(context.Context) error { return media.TraditionalASS(src, dst) })
	}
	f, err := s.episodeFile(ctx, id)
	if err != nil {
		return "", err
	}
	// One spelling per track (not s03 or s+3), so each is made and kept once.
	n, err := strconv.Atoi(track[min(1, len(track)):])
	if err != nil || len(track) < 2 || strconv.Itoa(n) != track[1:] {
		return "", ErrNoSuchTrack
	}
	if track[0] == 'f' {
		if n < 0 || n >= len(f.subtitles) {
			return "", ErrNoSuchTrack
		}
		sub := f.subtitles[n]
		// Key the cache by the subtitle's own time, so a replaced
		// subtitle file shows up without re-probing the video.
		fi, err := os.Stat(sub)
		if err != nil {
			return "", library.ErrFileMissing
		}
		// Key the cache by the file, not its place in the list, which
		// changes when files are added.
		key := sha256.Sum256([]byte(filepath.Base(sub)))
		dst := filepath.Join(s.cacheDir(id), "subs",
			"file-"+hex.EncodeToString(key[:6])+"-"+strconv.FormatInt(fi.ModTime().UnixNano(), 36)+".ass")
		return dst, s.ensure(ctx, dst, func(ctx context.Context) error {
			if isASS(sub) {
				return media.ASSFromFile(sub, dst)
			}
			if s.tools() == nil {
				return media.ErrNoFFmpeg
			}
			return s.tools().SubtitleFromSRT(ctx, sub, dst)
		})
	}
	if track[0] != 's' {
		return "", ErrNoSuchTrack
	}
	info, err := s.mediaInfo(ctx, f)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(info.Subtitles, func(t media.Track) bool { return t.Index == n })
	if i < 0 {
		return "", ErrNoSuchTrack
	}
	dst := filepath.Join(s.cacheDir(id), "subs", track+".ass")
	return dst, s.ensure(ctx, dst, func(ctx context.Context) error {
		return s.tools().SubtitleFromStream(ctx, f.video, info.Subtitles[i], dst)
	})
}
