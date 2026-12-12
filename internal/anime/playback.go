package anime

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/media"
	"golang.org/x/text/language"
)

// Errors shown to the user.
var (
	ErrNoSuchTrack   = apperr.New(apperr.NotFound, "no_such_track")
	ErrNoSuchVariant = apperr.New(apperr.NotFound, "no_such_variant")
	ErrNotReady      = apperr.New(apperr.NotFound, "previews_not_ready")
	// ErrUnreadable is an episode file ffprobe cannot read: cut short,
	// broken, or not a video.
	ErrUnreadable = apperr.New(apperr.Conflict, "episode_unreadable")
)

// Playback is how the player plays an episode.
type Playback struct {
	// HLS is true when the episode streams through ffmpeg; false means the
	// browser plays the file itself (only without ffmpeg).
	HLS      bool
	Duration float64
	Audio    []AudioTrack
	// DefaultAudio is the stream index played first, -1 for none.
	DefaultAudio int
	Subtitles    []SubtitleTrack
	// Fonts are the file names of the fonts attached to the video.
	Fonts      []string
	Storyboard bool
	// Opening and Ending are the opening and ending songs, from the file's
	// chapter marks; nil when no chapter is named as one.
	Opening, Ending *Span
}

// Span is a stretch of an episode, in seconds on the player's clock.
type Span struct {
	Start, End float64
}

// The chapter names releases give the opening and ending songs.
var (
	openingTitle = regexp.MustCompile(`(?i)^\s*(op(\s*\d+)?|opening\b.*|intro|オープニング.*|片[頭头].*|主題曲)\s*$`)
	endingTitle  = regexp.MustCompile(`(?i)^\s*(ed(\s*\d+)?|ending\b.*|outro|credits|エンディング.*|片尾.*)\s*$`)
)

// songOf finds the chapter whose name matches title. A chapter that is too
// short or too long to be a song is a misnamed mark.
func songOf(info *media.Info, title *regexp.Regexp) *Span {
	for _, c := range info.Chapters {
		if !title.MatchString(c.Title) {
			continue
		}
		if n := c.End - c.Start; n < 20 || n > 240 {
			continue
		}
		return &Span{Start: c.Start - info.StartTime, End: c.End - info.StartTime}
	}
	return nil
}

// AudioTrack is an audio stream the user can switch to.
type AudioTrack struct {
	Index int
	// Number is the track's place among the audio tracks, from 1.
	Number   int
	Title    string
	Language string
}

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

// episodeFile is an episode's video and subtitles on disk.
type episodeFile struct {
	id        int64
	video     string
	subtitles []string
	size      int64
	mtime     int64
}

func (s *Service) episodeFile(ctx context.Context, id int64) (*episodeFile, error) {
	var path sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT path FROM episodes WHERE id = ?`, id).Scan(&path)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !path.Valid) {
		return nil, ErrEpisodeNotFound
	}
	if err != nil {
		return nil, err
	}
	root, err := s.animeRoot(ctx)
	if err != nil {
		return nil, err
	}
	f := &episodeFile{id: id, video: filepath.Join(root, filepath.FromSlash(path.String))}
	fi, err := os.Stat(f.video)
	if err != nil {
		return nil, ErrFileMissing
	}
	f.size, f.mtime = fi.Size(), fi.ModTime().UnixNano()
	rows, err := s.db.QueryContext(ctx, `SELECT path FROM episode_subtitles WHERE episode_id = ? ORDER BY position`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var sub string
		if err := rows.Scan(&sub); err != nil {
			return nil, err
		}
		f.subtitles = append(f.subtitles, filepath.Join(root, filepath.FromSlash(sub)))
	}
	return f, rows.Err()
}

// cacheDir holds what is made from one episode's file: subtitles as ASS,
// attached fonts, the thumbnail and the storyboard.
func (s *Service) cacheDir(id int64) string {
	return filepath.Join(s.mediaDir, strconv.FormatInt(id, 10))
}

func (s *Service) lock(id int64) func() {
	m, _ := s.locks.LoadOrStore(id, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// mediaInfo returns what the episode's file holds, probing it the first
// time and whenever the file has changed. A new probe clears the cache.
func (s *Service) mediaInfo(ctx context.Context, f *episodeFile) (*media.Info, error) {
	defer s.lock(f.id)()
	var (
		size, mtime int64
		raw         string
	)
	err := s.db.QueryRowContext(ctx, `SELECT file_size, file_mtime, info FROM episode_media WHERE episode_id = ?`, f.id).
		Scan(&size, &mtime, &raw)
	if err == nil && size == f.size && mtime == f.mtime {
		var info media.Info
		if err := json.Unmarshal([]byte(raw), &info); err == nil {
			return s.withChapters(ctx, f, &info)
		}
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if s.tools() == nil {
		return nil, media.ErrNoFFmpeg
	}
	info, err := s.tools().Probe(ctx, f.video)
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && ctx.Err() == nil {
		slog.Warn("episode file unreadable", "episode", f.id, "err", err)
		return nil, ErrUnreadable
	}
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(info)
	if err != nil {
		return nil, err
	}
	if err := os.RemoveAll(s.cacheDir(f.id)); err != nil {
		return nil, err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO episode_media (episode_id, file_size, file_mtime, info, analyzed_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (episode_id) DO UPDATE SET file_size = excluded.file_size, file_mtime = excluded.file_mtime,
			info = excluded.info, has_thumbnail = 0, has_storyboard = 0, analyzed_at = excluded.analyzed_at`,
		f.id, f.size, f.mtime, string(data), time.Now().Unix())
	if err != nil {
		return nil, err
	}
	// The size recorded at import goes stale when the file is replaced.
	_, err = s.db.ExecContext(ctx, `UPDATE episodes SET size_bytes = ? WHERE id = ?`, f.size, f.id)
	return info, err
}

// withChapters reads the chapters of info stored before probes read them,
// without probing again: a new probe would throw away the stream cache.
func (s *Service) withChapters(ctx context.Context, f *episodeFile, info *media.Info) (*media.Info, error) {
	if info.Chapters != nil || s.tools() == nil {
		return info, nil
	}
	chapters, err := s.tools().Chapters(ctx, f.video)
	if err != nil {
		slog.Warn("reading chapters", "episode", f.id, "err", err)
		return info, nil
	}
	info.Chapters = chapters
	data, err := json.Marshal(info)
	if err != nil {
		return nil, err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE episode_media SET info = ? WHERE episode_id = ?`, string(data), f.id)
	return info, err
}

// Playback describes how to play an episode.
func (s *Service) Playback(ctx context.Context, id int64) (*Playback, error) {
	f, err := s.episodeFile(ctx, id)
	if err != nil {
		return nil, err
	}
	p := &Playback{DefaultAudio: -1}
	for i, sub := range f.subtitles {
		if isASS(sub) || s.tools() != nil {
			name := strings.TrimSuffix(filepath.Base(sub), filepath.Ext(sub))
			p.Subtitles = append(p.Subtitles, SubtitleTrack{ID: "f" + strconv.Itoa(i), Number: i + 1, Script: scriptOf(name)})
		}
	}
	if s.tools() == nil {
		// Without ffmpeg only files the browser plays on its own work.
		if ext := strings.ToLower(filepath.Ext(f.video)); ext != ".mp4" && ext != ".m4v" && ext != ".webm" {
			return nil, media.ErrNoFFmpeg
		}
		p.Subtitles = withTraditional(p.Subtitles)
		markDefaultSubtitle(p.Subtitles)
		return p, nil
	}
	info, err := s.mediaInfo(ctx, f)
	if err != nil {
		return nil, err
	}
	p.HLS = true
	p.Duration = info.Duration
	p.Opening = songOf(info, openingTitle)
	p.Ending = songOf(info, endingTitle)
	for i, a := range info.Audio {
		p.Audio = append(p.Audio, AudioTrack{Index: a.Index, Number: i + 1, Title: a.Title, Language: languageOf(a.Language)})
	}
	p.DefaultAudio = defaultAudio(info)
	for i, t := range info.Subtitles {
		p.Subtitles = append(p.Subtitles, SubtitleTrack{ID: "s" + strconv.Itoa(t.Index), Number: i + 1,
			Title: t.Title, Language: languageOf(t.Language), Script: scriptOf(t.Title), Default: t.Default})
	}
	p.Subtitles = withTraditional(p.Subtitles)
	markDefaultSubtitle(p.Subtitles)
	if p.Fonts, err = s.storedFonts(ctx, f, info); err != nil {
		// Subtitles still show, in the fallback font.
		slog.Warn("episode fonts not stored", "episode", id, "err", err)
		p.Fonts = nil
	}
	err = s.db.QueryRowContext(ctx, `SELECT has_storyboard FROM episode_media WHERE episode_id = ?`, id).Scan(&p.Storyboard)
	return p, err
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

// languageOf turns a stream's language tag ("jpn", "zh-TW") into its base
// BCP 47 code ("ja", "zh"); "" when unknown.
func languageOf(tag string) string {
	t, err := language.Parse(tag)
	if err != nil {
		return ""
	}
	if base, _ := t.Base(); base.String() != "und" {
		return base.String()
	}
	return ""
}

// defaultAudio is the track marked default, else the first Japanese one,
// else the first.
func defaultAudio(info *media.Info) int {
	if len(info.Audio) == 0 {
		return -1
	}
	for _, a := range info.Audio {
		if a.Default {
			return a.Index
		}
	}
	for _, a := range info.Audio {
		if l := strings.ToLower(a.Language); l == "jpn" || l == "ja" {
			return a.Index
		}
	}
	return info.Audio[0].Index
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
		return dst, s.ensure(id, dst, func() error { return media.TraditionalASS(src, dst) })
	}
	f, err := s.episodeFile(ctx, id)
	if err != nil {
		return "", err
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(track, "f")); err == nil && strings.HasPrefix(track, "f") {
		if n < 0 || n >= len(f.subtitles) {
			return "", ErrNoSuchTrack
		}
		sub := f.subtitles[n]
		// Key the cache by the subtitle's own time, so a replaced
		// subtitle file shows up without re-probing the video.
		fi, err := os.Stat(sub)
		if err != nil {
			return "", ErrFileMissing
		}
		// Key the cache by the file, not its place in the list, which
		// changes when files are added.
		key := sha256.Sum256([]byte(filepath.Base(sub)))
		dst := filepath.Join(s.cacheDir(id), "subs",
			"file-"+hex.EncodeToString(key[:6])+"-"+strconv.FormatInt(fi.ModTime().UnixNano(), 36)+".ass")
		return dst, s.ensure(id, dst, func() error {
			if isASS(sub) {
				return media.ASSFromFile(sub, dst)
			}
			if s.tools() == nil {
				return media.ErrNoFFmpeg
			}
			return s.tools().SubtitleFromSRT(ctx, sub, dst)
		})
	}
	n, err := strconv.Atoi(strings.TrimPrefix(track, "s"))
	if err != nil || !strings.HasPrefix(track, "s") {
		return "", ErrNoSuchTrack
	}
	info, err := s.mediaInfo(ctx, f)
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(info.Subtitles, func(t media.Track) bool { return t.Index == n }) {
		return "", ErrNoSuchTrack
	}
	dst := filepath.Join(s.cacheDir(id), "subs", track+".ass")
	return dst, s.ensure(id, dst, func() error { return s.tools().SubtitleFromStream(ctx, f.video, n, dst) })
}

// ensure runs make unless dst exists, one maker per episode at a time.
func (s *Service) ensure(id int64, dst string, make func() error) error {
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	defer s.lock(id)()
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	return make()
}

// HLS stream ----------------------------------------------------------------

type hlsSource struct {
	file *episodeFile
	info *media.Info
}

func (s *Service) hlsSource(ctx context.Context, id int64) (*hlsSource, error) {
	if s.tools() == nil {
		return nil, media.ErrNoFFmpeg
	}
	f, err := s.episodeFile(ctx, id)
	if err != nil {
		return nil, err
	}
	info, err := s.mediaInfo(ctx, f)
	if err != nil {
		return nil, err
	}
	return &hlsSource{file: f, info: info}, nil
}

// audio checks a requested audio stream; -1 picks the default.
func (h *hlsSource) audio(index int) (int, error) {
	if index < 0 {
		return defaultAudio(h.info), nil
	}
	if !slices.ContainsFunc(h.info.Audio, func(t media.Track) bool { return t.Index == index }) {
		return 0, ErrNoSuchTrack
	}
	return index, nil
}

func audioQuery(index int) string { return "?audio=" + strconv.Itoa(index) }

// HLSMaster is the episode's master playlist with audio stream audio.
func (s *Service) HLSMaster(ctx context.Context, id int64, audio int) (string, error) {
	h, err := s.hlsSource(ctx, id)
	if err != nil {
		return "", err
	}
	a, err := h.audio(audio)
	if err != nil {
		return "", err
	}
	return media.MasterPlaylist(h.info, audioQuery(a)), nil
}

// HLSPlaylist lists one rendition's segments.
func (s *Service) HLSPlaylist(ctx context.Context, id int64, variant string, audio int) (string, error) {
	h, err := s.hlsSource(ctx, id)
	if err != nil {
		return "", err
	}
	a, err := h.audio(audio)
	if err != nil {
		return "", err
	}
	v, ok := media.FindVariant(h.info, variant)
	if !ok {
		return "", ErrNoSuchVariant
	}
	return media.MediaPlaylist(h.info, v, audioQuery(a)), nil
}

// HLSSegment returns a segment's file once ffmpeg has written it.
func (s *Service) HLSSegment(ctx context.Context, id int64, variant string, audio, index int) (string, error) {
	h, err := s.hlsSource(ctx, id)
	if err != nil {
		return "", err
	}
	a, err := h.audio(audio)
	if err != nil {
		return "", err
	}
	v, ok := media.FindVariant(h.info, variant)
	if !ok {
		return "", ErrNoSuchVariant
	}
	return s.streamer().Segment(ctx, media.StreamSource{
		Key:  fmt.Sprintf("e%d-%x", id, h.file.mtime),
		Path: h.file.video, Info: h.info, Variant: v, Audio: a,
	}, index)
}

// Preview images --------------------------------------------------------------

// ThumbnailFile returns the episode's still image.
func (s *Service) ThumbnailFile(ctx context.Context, id int64) (string, error) {
	var has bool
	err := s.db.QueryRowContext(ctx, `SELECT has_thumbnail FROM episode_media WHERE episode_id = ?`, id).Scan(&has)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !has) {
		return "", ErrNotReady
	}
	return filepath.Join(s.cacheDir(id), "thumbnail.jpg"), err
}

var storyboardFile = regexp.MustCompile(`^(storyboard\.vtt|\d{1,4}\.jpg)$`)

// StoryboardFile returns the storyboard's VTT index or one of its sheets.
func (s *Service) StoryboardFile(ctx context.Context, id int64, name string) (string, error) {
	if !storyboardFile.MatchString(name) {
		return "", ErrNotReady
	}
	var has bool
	err := s.db.QueryRowContext(ctx, `SELECT has_storyboard FROM episode_media WHERE episode_id = ?`, id).Scan(&has)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !has) {
		return "", ErrNotReady
	}
	return filepath.Join(s.cacheDir(id), "storyboard", name), err
}
