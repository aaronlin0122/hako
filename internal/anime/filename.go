package anime

import (
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/aaronlin0122/hako/internal/place"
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
// when the admin picks an episode number by hand. bonusRe is the part
// that names an OVA's own episodes too.
var (
	creditsRe = regexp.MustCompile(`(?i)(^|[^a-z])(nc)?(op|ed)\d{0,2}([^a-z]|$)|(^|[^a-z])(ncop|nced|pv|cm|menu|preview|trailer|teaser)([^a-z]|$)`)
	bonusRe   = regexp.MustCompile(`(?i)(^|[^a-z])(sp\d{0,2}|ova|oad|special)([^a-z]|$)`)
)

// Patterns that name the episode, most explicit first. Group 1 is the
// number; what follows it may not be another digit, so "S01E05.1080p" is 5.
var episodeRes = []*regexp.Regexp{
	regexp.MustCompile(`(?i)S\d{1,2}E(\d{1,4}(?:\.\d)?)(?:v\d)?(?:[^0-9]|$)`),
	regexp.MustCompile(`第\s*(\d{1,3}(?:\.\d)?)\s*[話话集回]`),
	regexp.MustCompile(`(?i)(?:^|[^a-z])EP?\.?\s?(\d{1,3}(?:\.\d)?)(?:v\d)?(?:[^0-9a-z]|$)`),
	regexp.MustCompile(` - (\d{1,3}(?:\.\d)?)(?:v\d)?(?:[^0-9]|$)`),
	regexp.MustCompile(`[\[【](\d{1,3}(?:\.\d)?)(?:v\d)?(?:\s?END)?[\]】]`),
	// "Title 03 - Subtitle": the number just before a dash.
	regexp.MustCompile(`(?:^|[\s_])(\d{1,3})(?:v\d)? - `),
}

// "第五話": the number in Chinese numerals.
var kanjiEpisodeRe = regexp.MustCompile(`第\s*([〇零一二兩两三四五六七八九十百]+)\s*[話话集回]`)

// Technical tags that contain numbers but are never the episode.
var noiseRe = regexp.MustCompile(`(?i)\d{3,4}[pi]|\d{3,4}x\d{3,4}|[xh]\.?26[45]|\d{1,2}[- ]?bit|\b(19|20)\d{2}\b|[\[(][0-9a-f]{8}[\])]|\bv\d\b|(aac|flac|ac3|dts)\s?\d(\.\d)?|\d\.\d(?:ch)?\b`)

// Last resort: numbers, each checked to stand on its own.
var (
	numberRe   = regexp.MustCompile(`(?i)\d+(?:\.5)?(?:v\d)?`)
	versionRe  = regexp.MustCompile(`(?i)\dv(\d)(?:[^0-9a-z]|$)`)
	separators = " _.-[]"
)

// ParseEpisode reads the episode number from a video file name. extra is
// true for credits, trailers and specials; ok is false when no number was
// found. For an OVA, "OVA 2" and "SP 2" name its episodes, not extras.
func ParseEpisode(name string, ova bool) (number float64, ok, extra bool) {
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	named := stripBrackets(base)
	if creditsRe.MatchString(named) || !ova && bonusRe.MatchString(named) {
		return 0, false, true
	}
	for _, re := range episodeRes {
		if m := re.FindStringSubmatch(base); m != nil {
			if n, err := strconv.ParseFloat(m[1], 64); err == nil {
				return n, true, false
			}
		}
	}
	if m := kanjiEpisodeRe.FindStringSubmatch(base); m != nil {
		if n := kanjiNumber(m[1]); n > 0 {
			return float64(n), true, false
		}
	}
	cleaned := noiseRe.ReplaceAllString(base, " ")
	// The episode usually follows the title, so take the last number that
	// stands on its own.
	for _, loc := range slices.Backward(numberRe.FindAllStringIndex(cleaned, -1)) {
		before, after := loc[0] == 0 || strings.ContainsRune(separators, rune(cleaned[loc[0]-1])),
			loc[1] == len(cleaned) || strings.ContainsRune(separators, rune(cleaned[loc[1]]))
		digits, _, _ := strings.Cut(strings.ToLower(cleaned[loc[0]:loc[1]]), "v")
		if !before || !after || len(strings.TrimSuffix(digits, ".5")) > 3 {
			continue
		}
		n, err := strconv.ParseFloat(digits, 64)
		return n, err == nil, false
	}
	return 0, false, false
}

// Version is a release's revision: 2 for "- 05v2", 1 when not marked.
func Version(name string) int {
	if m := versionRe.FindStringSubmatch(filepath.Base(name)); m != nil {
		return int(m[1][0] - '0')
	}
	return 1
}

// kanjiNumber reads 一 to 九百九十九; 0 if it is not such a number.
func kanjiNumber(s string) int {
	digit := map[rune]int{'〇': 0, '零': 0, '一': 1, '二': 2, '兩': 2, '两': 2, '三': 3, '四': 4, '五': 5,
		'六': 6, '七': 7, '八': 8, '九': 9}
	total, cur := 0, -1
	for _, r := range s {
		switch r {
		case '百', '十':
			unit := 10
			if r == '百' {
				unit = 100
			}
			if cur < 0 {
				cur = 1
			}
			total += cur * unit
			cur = -1
		default:
			d, ok := digit[r]
			if !ok {
				return 0
			}
			if cur > 0 {
				cur = cur*10 + d // "二〇" written digit by digit
			} else {
				cur = d
			}
		}
	}
	if cur > 0 {
		total += cur
	}
	return total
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

// FolderName is the name of the work's folder: "Title (2023)".
func FolderName(title, airDate string) string {
	name := place.SafeName(title)
	if len(airDate) >= 4 {
		name += " (" + airDate[:4] + ")"
	}
	return name
}

// EpisodeBase is an episode's file name without extension:
// "Title - S01E05". Subtitles add a language tag and their own extension.
func EpisodeBase(title string, number float64) string {
	return place.SafeName(title) + " - S01E" + FormatNumber(number)
}
