package anime

import (
	"context"
	"database/sql"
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

	"golang.org/x/text/language"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/media"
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
	// chapter marks, else as found by ear (see songs.go); nil when neither
	// knows one.
	Opening, Ending *Span
}

// Span is a stretch of an episode, in seconds on the player's clock.
type Span struct {
	Start, End float64
	// Auto: the player may skip it without asking. A song found by ear
	// that is shorter or longer than the work's others may be a part of it
	// played over the story.
	Auto bool
}

// songTitle is what releases name a song's chapter: named for it, or, where
// no chapter is, a vaguer name ("Intro" is also what some call a cold open).
type songTitle struct{ named, vague *regexp.Regexp }

// The chapter names releases give the opening and ending songs.
var (
	openingTitle = songTitle{
		regexp.MustCompile(`(?i)^\s*(op(\s*\d+)?|opening\b.*|オープニング.*|片[頭头].*|主題曲)\s*$`),
		regexp.MustCompile(`(?i)^\s*intro\s*$`),
	}
	endingTitle = songTitle{
		regexp.MustCompile(`(?i)^\s*(ed(\s*\d+)?|ending\b.*|エンディング.*|片尾.*)\s*$`),
		regexp.MustCompile(`(?i)^\s*(outro|credits)\s*$`),
	}
	// songEnd names the chapter after a song, where it ends: "Opening End".
	songEnd = regexp.MustCompile(`(?i)\bend\s*$`)
)

// songOf finds the chapter named for the song, else one vaguely named for
// it. A chapter that is too short or too long to be a song is a misnamed
// mark. Only one named for the song is skipped without asking: "Intro" may
// be the story's cold open.
func songOf(info *media.Info, title songTitle) *Span {
	for _, name := range []*regexp.Regexp{title.named, title.vague} {
		for _, c := range info.Chapters {
			if !name.MatchString(c.Title) || songEnd.MatchString(c.Title) {
				continue
			}
			if n := c.End - c.Start; n < 20 || n > 240 {
				continue
			}
			return &Span{Start: c.Start - info.StartTime, End: c.End - info.StartTime, Auto: name == title.named}
		}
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
		return nil, library.ErrFileMissing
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

// lock holds key, an episode ID or a file being made, until the returned
// function is called.
func (s *Service) lock(key any) func() {
	m, _ := s.locks.LoadOrStore(key, &sync.Mutex{})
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
			return s.filledIn(ctx, f, &info)
		}
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if s.tools() == nil {
		return nil, media.ErrNoFFmpeg
	}
	info, err := s.tools().Probe(ctx, f.video)
	if exit := (*exec.ExitError)(nil); (errors.As(err, &exit) || errors.Is(err, media.ErrBadFile)) && ctx.Err() == nil {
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

// filledIn reads what info, stored by an older probe, lacks (its chapters
// and field order), without probing again: a new probe would throw away
// the stream cache.
func (s *Service) filledIn(ctx context.Context, f *episodeFile, info *media.Info) (*media.Info, error) {
	if !info.Stale() || s.tools() == nil {
		return info, nil
	}
	if err := s.tools().FillIn(ctx, f.video, info); err != nil {
		slog.Warn("reading chapters and field order", "episode", f.id, "err", err)
		return info, nil
	}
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
		if !BrowserPlays(f.video) {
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
	if p.Opening == nil || p.Ending == nil {
		opening, ending, err := s.foundSongs(ctx, f)
		if err != nil {
			return nil, err
		}
		if p.Opening == nil {
			p.Opening = opening
		}
		if p.Ending == nil {
			p.Ending = ending
		}
	}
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

// ensure runs make unless dst exists, one maker per file at a time. It does
// not hold the episode, so its stream plays on while a subtitle is made.
func (s *Service) ensure(ctx context.Context, dst string, make func(ctx context.Context) error) error {
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	defer s.lock(dst)()
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	// A few at a time: each may read a whole episode, and anyone with the
	// episode or a link to it can ask for every track of every episode.
	select {
	case s.making <- struct{}{}:
		defer func() { <-s.making }()
	case <-ctx.Done():
		return ctx.Err()
	}
	// Made to the end even when the asker goes, so the work is kept, not
	// thrown away and asked for again.
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), makeTimeout)
	defer cancel()
	return make(work)
}

// makeTimeout bounds a file ensure makes: a subtitle track or the fonts
// of one episode.
const makeTimeout = 10 * time.Minute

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
	return media.MasterPlaylist(h.info, a >= 0, audioQuery(a)), nil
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
// viewer is who asks, as media.StreamSource.Viewer.
func (s *Service) HLSSegment(ctx context.Context, id int64, variant string, audio, index int, viewer string) (string, error) {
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
		Path: h.file.video, Info: h.info, Variant: v, Audio: a, Viewer: viewer,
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

// BrowserPlays reports whether a browser plays the video file at path on
// its own: without ffmpeg, only such files play.
func BrowserPlays(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".m4v", ".webm":
		return true
	}
	return false
}
