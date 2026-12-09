package anime

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Video and subtitle extensions hako imports, lower case.
var (
	videoExts    = map[string]bool{".mp4": true, ".m4v": true, ".mkv": true, ".webm": true}
	subtitleExts = map[string]bool{".ass": true, ".ssa": true, ".srt": true}
)

// IsVideo reports whether name looks like a video file hako can import.
func IsVideo(name string) bool { return videoExts[strings.ToLower(filepath.Ext(name))] }

// IsSubtitle reports whether name looks like a subtitle file.
func IsSubtitle(name string) bool { return subtitleExts[strings.ToLower(filepath.Ext(name))] }

// Opening and ending credits, trailers, menus and specials: imported only
// when the admin picks an episode number by hand.
var extraRe = regexp.MustCompile(`(?i)(^|[^a-z])(nc)?(op|ed)\d{0,2}([^a-z]|$)|(^|[^a-z])(ncop|nced|pv|cm|menu|preview|sp\d{0,2}|ova|oad|special|trailer|teaser)([^a-z]|$)`)

// Patterns that name the episode, most explicit first. Group 1 is the number.
var episodeRes = []*regexp.Regexp{
	regexp.MustCompile(`(?i)S\d{1,2}E(\d{1,3}(?:\.\d)?)`),
	regexp.MustCompile(`第\s*(\d{1,3}(?:\.\d)?)\s*[話话集回]`),
	regexp.MustCompile(`(?i)(?:^|[^a-z])EP?\.?\s?(\d{1,3}(?:\.\d)?)(?:v\d)?(?:[^0-9a-z]|$)`),
	regexp.MustCompile(` - (\d{1,3}(?:\.\d)?)(?:v\d)?(?:[^0-9]|$)`),
	regexp.MustCompile(`[\[【](\d{1,3}(?:\.\d)?)(?:v\d)?(?:\s?END)?[\]】]`),
}

// Technical tags that contain numbers but are never the episode.
var noiseRe = regexp.MustCompile(`(?i)\d{3,4}[pi]|\d{3,4}x\d{3,4}|[xh]\.?26[45]|\d{1,2}[- ]?bit|\b(19|20)\d{2}\b|[\[(][0-9a-f]{8}[\])]|\bv\d\b|(aac|flac|ac3|dts)\s?\d(\.\d)?|\d\.\d(?:ch)?\b`)

// Last resort: a number standing on its own.
var bareNumberRe = regexp.MustCompile(`(?:^|[\s_.\-\[\]])(\d{1,3}(?:\.5)?)(?:v\d)?(?:[\s_.\-\[\]]|$)`)

// ParseEpisode reads the episode number from a video file name. extra is
// true for credits, trailers and specials; ok is false when no number was
// found.
func ParseEpisode(name string) (number float64, ok, extra bool) {
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	if extraRe.MatchString(stripBrackets(base)) {
		return 0, false, true
	}
	for _, re := range episodeRes {
		if m := re.FindStringSubmatch(base); m != nil {
			if n, err := strconv.ParseFloat(m[1], 64); err == nil {
				return n, true, false
			}
		}
	}
	cleaned := noiseRe.ReplaceAllString(base, " ")
	matches := bareNumberRe.FindAllStringSubmatch(cleaned, -1)
	if len(matches) == 0 {
		return 0, false, false
	}
	// The episode usually follows the title, so take the last bare number.
	n, err := strconv.ParseFloat(matches[len(matches)-1][1], 64)
	return n, err == nil, false
}

// stripBrackets drops the release group in the leading [..] so a group name
// such as "[OP-Subs]" is not mistaken for an opening.
func stripBrackets(s string) string {
	if strings.HasPrefix(s, "[") {
		if i := strings.Index(s, "]"); i > 0 {
			return s[i+1:]
		}
	}
	return s
}

// FormatNumber prints 1 as "01" and 12.5 as "12.5".
func FormatNumber(n float64) string {
	if n == float64(int(n)) {
		return pad2(int(n))
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

var unsafeChars = strings.NewReplacer(
	`<`, "＜", `>`, "＞", `:`, "：", `"`, "＂", `/`, "／", `\`, "＼", `|`, "｜", `?`, "？", `*`, "＊",
)

// SafeName makes s usable as a Windows file or folder name, replacing
// reserved characters with their full-width forms.
func SafeName(s string) string {
	s = unsafeChars.Replace(strings.TrimSpace(s))
	s = strings.Map(func(r rune) rune {
		if r < 32 {
			return -1
		}
		return r
	}, s)
	s = strings.TrimRight(s, ". ")
	if s == "" {
		return "未命名"
	}
	return s
}

// FolderName is the work's folder under anime: "Title (2023)".
func FolderName(title, airDate string) string {
	name := SafeName(title)
	if len(airDate) >= 4 {
		name += " (" + airDate[:4] + ")"
	}
	return name
}

// EpisodeBase is an episode's file name without extension:
// "Title - S01E05". Subtitles add a language tag and their own extension.
func EpisodeBase(title string, number float64) string {
	return SafeName(title) + " - S01E" + FormatNumber(number)
}
