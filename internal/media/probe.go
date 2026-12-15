package media

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Info is what a video file holds, as ffprobe reports it.
type Info struct {
	Duration  float64 `json:"duration"`
	StartTime float64 `json:"startTime"`
	Bitrate   int     `json:"bitrate" doc:"Whole file, bits per second"`
	Container string  `json:"container"`
	Video     Video   `json:"video"`
	Audio     []Track `json:"audio"`
	Subtitles []Track `json:"subtitles"`
	Fonts     []Font  `json:"fonts"`
	// Keyframes are the video keyframe times in seconds, on the file's own
	// clock (StartTime included).
	Keyframes []float64 `json:"keyframes"`
	// Chapters are the file's chapter marks, on the file's own clock. Probe
	// always sets it, empty when there are none: nil means the info was
	// stored before chapters were read.
	Chapters []Chapter `json:"chapters"`
}

// Chapter is one chapter mark, as mkv releases carry for the opening,
// the episode's parts and the ending.
type Chapter struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Title string  `json:"title"`
}

// Video is the first video stream.
type Video struct {
	Index   int    `json:"index"`
	Codec   string `json:"codec"`
	Profile string `json:"profile"`
	PixFmt  string `json:"pixFmt"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	// FieldOrder is ffprobe's: progressive, tt, bb, tb, bt or unknown.
	// Info stored before probes read it has none.
	FieldOrder string `json:"fieldOrder,omitempty"`
}

// Interlaced reports whether the video is stored as fields, as TV
// recordings and some DVDs are: browsers show it combed.
func (v Video) Interlaced() bool {
	switch v.FieldOrder {
	case "tt", "bb", "tb", "bt":
		return true
	}
	return false
}

// Track is an audio or subtitle stream.
type Track struct {
	Index    int    `json:"index" doc:"Stream index in the file"`
	Codec    string `json:"codec"`
	Language string `json:"language"`
	Title    string `json:"title"`
	Channels int    `json:"channels,omitempty"`
	Default  bool   `json:"default"`
}

// Font is a font attached to the file, as mkv files carry for their
// subtitles.
type Font struct {
	Index    int    `json:"index"`
	Filename string `json:"filename"`
}

// textSubtitleCodecs are the subtitle formats that convert to ASS. Image
// subtitles (PGS, VobSub) are left out.
var textSubtitleCodecs = []string{"ass", "ssa", "subrip", "webvtt", "mov_text", "text"}

var fontExts = []string{".ttf", ".otf", ".ttc", ".woff", ".woff2"}

// CanCopyVideo reports whether browsers decode the video stream as it is:
// 8-bit H.264 in 4:2:0, and not interlaced. Such a stream is remuxed,
// never re-encoded.
func (i *Info) CanCopyVideo() bool {
	return i.Video.Codec == "h264" && (i.Video.PixFmt == "yuv420p" || i.Video.PixFmt == "yuvj420p") &&
		!i.Video.Interlaced()
}

// CanPlayDirectly reports whether the file itself plays in a browser.
func (i *Info) CanPlayDirectly() bool {
	if !i.CanCopyVideo() || !strings.Contains(i.Container, "mp4") {
		return false
	}
	for _, a := range i.Audio {
		if a.Codec != "aac" && a.Codec != "mp3" {
			return false
		}
	}
	return true
}

type probeOutput struct {
	Format struct {
		FormatName string `json:"format_name"`
		Duration   string `json:"duration"`
		StartTime  string `json:"start_time"`
		BitRate    string `json:"bit_rate"`
	} `json:"format"`
	Streams []struct {
		Index       int               `json:"index"`
		CodecType   string            `json:"codec_type"`
		CodecName   string            `json:"codec_name"`
		Profile     string            `json:"profile"`
		PixFmt      string            `json:"pix_fmt"`
		FieldOrder  string            `json:"field_order"`
		Width       int               `json:"width"`
		Height      int               `json:"height"`
		Channels    int               `json:"channels"`
		Tags        map[string]string `json:"tags"`
		Disposition map[string]int    `json:"disposition"`
	} `json:"streams"`
	Chapters []probeChapter `json:"chapters"`
}

type probeChapter struct {
	StartTime string            `json:"start_time"`
	EndTime   string            `json:"end_time"`
	Tags      map[string]string `json:"tags"`
}

func chaptersOf(ps []probeChapter) []Chapter {
	cs := make([]Chapter, 0, len(ps))
	for _, p := range ps {
		c := Chapter{Title: p.Tags["title"] + p.Tags["TITLE"]}
		c.Start, _ = strconv.ParseFloat(p.StartTime, 64)
		c.End, _ = strconv.ParseFloat(p.EndTime, 64)
		cs = append(cs, c)
	}
	return cs
}

// Probe reads path's streams, chapters and keyframes.
func (t *Tools) Probe(ctx context.Context, path string) (*Info, error) {
	out, err := t.run(ctx, t.FFprobe, "-v", "error", "-print_format", "json", "-show_format", "-show_streams",
		"-show_chapters", path)
	if err != nil {
		return nil, err
	}
	var p probeOutput
	if err := json.Unmarshal(out, &p); err != nil {
		return nil, fmt.Errorf("ffprobe output: %w", err)
	}
	info := &Info{Container: p.Format.FormatName, Video: Video{Index: -1}, Chapters: chaptersOf(p.Chapters)}
	info.Duration, _ = strconv.ParseFloat(p.Format.Duration, 64)
	info.StartTime, _ = strconv.ParseFloat(p.Format.StartTime, 64)
	info.Bitrate, _ = strconv.Atoi(p.Format.BitRate)
	for _, s := range p.Streams {
		tag := func(k string) string { return s.Tags[k] + s.Tags[strings.ToUpper(k)] }
		track := Track{
			Index: s.Index, Codec: s.CodecName, Language: tag("language"), Title: tag("title"),
			Default: s.Disposition["default"] == 1,
		}
		switch s.CodecType {
		case "video":
			if info.Video.Index >= 0 || s.Disposition["attached_pic"] == 1 {
				continue
			}
			info.Video = Video{Index: s.Index, Codec: s.CodecName, Profile: s.Profile, PixFmt: s.PixFmt,
				Width: s.Width, Height: s.Height, FieldOrder: fieldOrder(s.FieldOrder)}
		case "audio":
			track.Channels = s.Channels
			info.Audio = append(info.Audio, track)
		case "subtitle":
			if slices.Contains(textSubtitleCodecs, s.CodecName) {
				info.Subtitles = append(info.Subtitles, track)
			}
		case "attachment":
			name := tag("filename")
			mime := tag("mimetype")
			if slices.Contains(fontExts, strings.ToLower(filepath.Ext(name))) || strings.Contains(mime, "font") {
				info.Fonts = append(info.Fonts, Font{Index: s.Index, Filename: name})
			}
		}
	}
	if info.Video.Index < 0 {
		return nil, fmt.Errorf("%w: no video stream in %s", ErrBadFile, filepath.Base(path))
	}
	if info.Keyframes, err = t.keyframes(ctx, path, info.Video.Index); err != nil {
		return nil, err
	}
	return info, nil
}

// Stale reports whether info was stored before Probe read all it reads
// now; FillIn reads the rest.
func (i *Info) Stale() bool { return i.Chapters == nil || i.Video.FieldOrder == "" }

// FillIn reads what info, stored by an older Probe, lacks: the chapter
// marks and the video's field order.
func (t *Tools) FillIn(ctx context.Context, path string, info *Info) error {
	out, err := t.run(ctx, t.FFprobe, "-v", "error", "-print_format", "json", "-show_chapters",
		"-show_entries", "stream=index,field_order", path)
	if err != nil {
		return err
	}
	var p probeOutput
	if err := json.Unmarshal(out, &p); err != nil {
		return fmt.Errorf("ffprobe output: %w", err)
	}
	info.Chapters = chaptersOf(p.Chapters)
	info.Video.FieldOrder = "unknown"
	for _, s := range p.Streams {
		if s.Index == info.Video.Index {
			info.Video.FieldOrder = fieldOrder(s.FieldOrder)
		}
	}
	return nil
}

// fieldOrder is ffprobe's field order, never empty: that marks Info
// stored before it was read.
func fieldOrder(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

// keyframes lists the video keyframe times by reading packets only, without
// decoding: about a tenth of a second for an episode.
func (t *Tools) keyframes(ctx context.Context, path string, stream int) ([]float64, error) {
	out, err := t.run(ctx, t.FFprobe, "-v", "error", "-select_streams", strconv.Itoa(stream),
		"-show_entries", "packet=pts_time,flags", "-of", "csv=p=0", path)
	if err != nil {
		return nil, err
	}
	var keys []float64
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		ts, flags, ok := strings.Cut(sc.Text(), ",")
		if !ok || !strings.HasPrefix(flags, "K") {
			continue
		}
		if v, err := strconv.ParseFloat(ts, 64); err == nil {
			keys = append(keys, v)
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys), sc.Err()
}
