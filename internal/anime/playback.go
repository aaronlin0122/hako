package anime

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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
	"github.com/aaronlin0122/hako/internal/atomicfile"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/media"
	"github.com/aaronlin0122/hako/internal/place"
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
	// ErrAnalysisFailed ends an analysis job in which some files could not be
	// read, naming the first; ErrAnalysisFailedOne, one in which one could not.
	ErrAnalysisFailed    = apperr.New(apperr.Internal, "analysis_failed")
	ErrAnalysisFailedOne = apperr.New(apperr.Internal, "analysis_failed_one")
)

const analyzeJobKind = "media.analyze"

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
	Script  string
	Default bool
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

// markDefaultSubtitle picks the subtitle shown first: the file next to the
// video, else Traditional Chinese, else the one the file marks, else the
// first.
func markDefaultSubtitle(subs []SubtitleTrack) {
	if len(subs) == 0 {
		return
	}
	pick := -1
	for i, t := range subs {
		if strings.HasPrefix(t.ID, "f") {
			pick = i
			break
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
// first time.
func (s *Service) SubtitleFile(ctx context.Context, id int64, track string) (string, error) {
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

// The fonts attached to videos are kept once each in a shared folder,
// named by their content. Episodes of one release mostly carry the same
// fonts, often megabytes of them, and the browser then fetches each once
// rather than once an episode.
const fontsDir = "fonts"

// fontIndex lists, in the episode's cache, the stored names of its fonts.
const fontIndex = "fonts.json"

var (
	storedFontName = regexp.MustCompile(`^[0-9a-f]{64}(\.[a-z0-9]{1,5})?$`)
	plainExt       = regexp.MustCompile(`^\.[a-z0-9]{1,5}$`)
)

// FontFile returns a stored font by the name Playback gave it.
func (s *Service) FontFile(name string) (string, error) {
	if !storedFontName.MatchString(name) {
		return "", ErrNoSuchTrack
	}
	path := filepath.Join(s.mediaDir, fontsDir, name)
	if _, err := os.Stat(path); err != nil {
		return "", ErrNoSuchTrack
	}
	return path, nil
}

// storedFonts returns the stored names of the fonts attached to the
// episode's video, storing them the first time.
func (s *Service) storedFonts(ctx context.Context, f *episodeFile, info *media.Info) ([]string, error) {
	if len(info.Fonts) == 0 {
		return nil, nil
	}
	index := filepath.Join(s.cacheDir(f.id), fontIndex)
	if err := s.ensure(f.id, index, func() error { return s.storeFonts(ctx, f, info, index) }); err != nil {
		return nil, err
	}
	names, err := s.readFontIndex(index)
	if err == nil {
		return names, nil
	}
	// The shared folder was cleared, or the index is damaged: store again.
	if err := os.Remove(index); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err := s.ensure(f.id, index, func() error { return s.storeFonts(ctx, f, info, index) }); err != nil {
		return nil, err
	}
	return s.readFontIndex(index)
}

// readFontIndex reads an episode's font names, failing when one of the
// fonts is no longer stored.
func (s *Service) readFontIndex(index string) ([]string, error) {
	raw, err := os.ReadFile(index)
	if err != nil {
		return nil, err
	}
	var names []string
	if err := json.Unmarshal(raw, &names); err != nil {
		return nil, err
	}
	for _, name := range names {
		if _, err := s.FontFile(name); err != nil {
			return nil, err
		}
	}
	return names, nil
}

// storeFonts extracts the episode's fonts, moves each into the shared
// folder under the hash of its content, and writes the episode's index.
func (s *Service) storeFonts(ctx context.Context, f *episodeFile, info *media.Info, index string) error {
	tmp := filepath.Join(s.cacheDir(f.id), "fonts")
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := s.tools().ExtractFonts(ctx, f.video, info.Fonts, tmp); err != nil {
		return err
	}
	store := filepath.Join(s.mediaDir, fontsDir)
	if err := os.MkdirAll(store, 0o755); err != nil {
		return err
	}
	names := []string{}
	for _, font := range info.Fonts {
		path := filepath.Join(tmp, media.FontFileName(font))
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		name := hex.EncodeToString(sum[:]) + fontExt(font.Filename)
		if slices.Contains(names, name) {
			continue
		}
		dst := filepath.Join(store, name)
		if _, err := os.Stat(dst); err != nil {
			// Another episode may store the same font at the same moment;
			// either copy will do.
			if err := os.Rename(path, dst); err != nil {
				if _, statErr := os.Stat(dst); statErr != nil {
					return err
				}
			}
		}
		names = append(names, name)
	}
	data, err := json.Marshal(names)
	if err != nil {
		return err
	}
	return atomicfile.Write(index, data)
}

// PruneFonts removes stored fonts that no episode lists any more, as when
// their works were removed. A font stored in the last day is kept, since an
// episode storing it may not have written its index yet; and an episode
// whose font went missing stores it again on its next play.
func (s *Service) PruneFonts(now time.Time) error {
	store := filepath.Join(s.mediaDir, fontsDir)
	stored, err := os.ReadDir(store)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	caches, err := os.ReadDir(s.mediaDir)
	if err != nil {
		return err
	}
	used := map[string]bool{}
	for _, c := range caches {
		if !c.IsDir() || c.Name() == fontsDir {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(s.mediaDir, c.Name(), fontIndex))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		var names []string
		if err := json.Unmarshal(raw, &names); err != nil {
			// A damaged index is written again on its episode's next play;
			// until then it keeps nothing.
			continue
		}
		for _, name := range names {
			used[name] = true
		}
	}
	for _, e := range stored {
		if used[e.Name()] || !storedFontName.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil || now.Sub(info.ModTime()) < 24*time.Hour {
			continue
		}
		// A font someone is fetching cannot be removed on Windows; the next
		// day's run takes it.
		if err := os.Remove(filepath.Join(store, e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) &&
			!errors.Is(place.InUse(err), place.ErrInUse) {
			return err
		}
	}
	return nil
}

// fontExt is the font file's extension, lower case, when it is a plain one.
func fontExt(filename string) string {
	ext := strings.ToLower(filepath.Ext(strings.ReplaceAll(filename, "\\", "/")))
	if plainExt.MatchString(ext) {
		return ext
	}
	return ""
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

// Analysis job --------------------------------------------------------------

type analyzePayload struct {
	// WorkID limits the job to one work; 0 means every episode.
	WorkID int64 `json:"workId,omitempty"`
}

// EnqueueAnalysis queues the background job that reads each episode's
// file and makes its thumbnail and storyboard, unless one is already
// waiting. workID 0 covers the whole library and replaces the failed
// analysis jobs before it.
func (s *Service) EnqueueAnalysis(ctx context.Context, workID int64) error {
	if s.tools() == nil {
		return nil
	}
	if workID == 0 {
		// A run over the whole library reports every unreadable file again,
		// so the failures of earlier runs would only repeat it.
		if _, err := s.db.ExecContext(ctx, `DELETE FROM jobs WHERE kind = ? AND status = ?`,
			analyzeJobKind, jobs.Failed); err != nil {
			return err
		}
	}
	var pending bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM jobs WHERE kind = ? AND status = ?)`,
		analyzeJobKind, jobs.Queued).Scan(&pending); err != nil {
		return err
	}
	if pending && workID == 0 {
		return nil
	}
	_, err := s.jobs.Enqueue(ctx, analyzeJobKind, "", analyzePayload{WorkID: workID})
	return err
}

func (s *Service) runAnalyze(ctx context.Context, job *jobs.Job, progress jobs.Progress) error {
	var p analyzePayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM episodes WHERE path IS NOT NULL AND (? = 0 OR work_id = ?)
		ORDER BY work_id, number`, p.WorkID, p.WorkID)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	progress(0, len(ids))
	var (
		failed      int
		firstFailed int64
	)
	for i, id := range ids {
		ok, err := s.analyzeUnlessBroken(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			if failed == 0 {
				firstFailed = id
			}
			failed++
		}
		progress(i+1, len(ids))
	}
	if failed == 0 {
		return nil
	}
	var (
		title  string
		number float64
	)
	if err := s.db.QueryRowContext(ctx, `SELECT w.title, e.number FROM episodes e JOIN works w ON w.id = e.work_id
		WHERE e.id = ?`, firstFailed).Scan(&title, &number); err != nil {
		return err
	}
	episode := strconv.FormatFloat(number, 'f', -1, 64)
	if failed == 1 {
		return ErrAnalysisFailedOne.With("title", title, "episode", episode)
	}
	return ErrAnalysisFailed.With("count", failed, "title", title, "episode", episode)
}

// analyzeUnlessBroken analyzes one episode, unless its file failed before
// and has not changed since, and remembers the file when it fails. It
// reports whether the file could be read; an error means the job cannot
// go on.
func (s *Service) analyzeUnlessBroken(ctx context.Context, id int64) (bool, error) {
	f, err := s.episodeFile(ctx, id)
	if errors.Is(err, ErrFileMissing) {
		return true, nil // nothing to analyze; the work page shows the file as missing
	}
	if err != nil {
		return false, err
	}
	var size, mtime int64
	err = s.db.QueryRowContext(ctx, `SELECT file_size, file_mtime FROM analysis_failures WHERE episode_id = ?`, id).
		Scan(&size, &mtime)
	if err == nil && size == f.size && mtime == f.mtime {
		slog.Info("episode analysis skipped: the file failed before and has not changed", "episode", id, "file", f.video)
		return false, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if err := s.analyzeOne(ctx, f); err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		slog.Warn("episode analysis failed", "episode", id, "err", err)
		_, err := s.db.ExecContext(ctx, `INSERT INTO analysis_failures (episode_id, file_size, file_mtime, failed_at)
			VALUES (?, ?, ?, ?) ON CONFLICT (episode_id) DO UPDATE SET file_size = excluded.file_size,
			file_mtime = excluded.file_mtime, failed_at = excluded.failed_at`,
			id, f.size, f.mtime, time.Now().Unix())
		return false, err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM analysis_failures WHERE episode_id = ?`, id)
	return true, err
}

// analyzeOne probes an episode and makes what is still missing.
func (s *Service) analyzeOne(ctx context.Context, f *episodeFile) error {
	id := f.id
	info, err := s.mediaInfo(ctx, f)
	if err != nil {
		return err
	}
	var thumb, board bool
	if err := s.db.QueryRowContext(ctx, `SELECT has_thumbnail, has_storyboard FROM episode_media WHERE episode_id = ?`, id).
		Scan(&thumb, &board); err != nil {
		return err
	}
	dir := s.cacheDir(id)
	if !thumb {
		if err := s.tools().Thumbnail(ctx, f.video, info, 640, filepath.Join(dir, "thumbnail.jpg")); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE episode_media SET has_thumbnail = 1 WHERE episode_id = ?`, id); err != nil {
			return err
		}
	}
	if !board {
		sheet := func(name string) string {
			return "/api/anime/episodes/" + strconv.FormatInt(id, 10) + "/storyboard/" + name
		}
		if err := s.tools().Storyboard(ctx, f.video, info, filepath.Join(dir, "storyboard"), sheet); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE episode_media SET has_storyboard = 1 WHERE episode_id = ?`, id); err != nil {
			return err
		}
	}
	// Subtitles and fonts are made on first play otherwise; doing it now
	// makes that first play start sooner.
	_, err = s.storedFonts(ctx, f, info)
	return err
}
