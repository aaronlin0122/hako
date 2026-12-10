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
}

// Video is the first video stream.
type Video struct {
	Index   int    `json:"index"`
	Codec   string `json:"codec"`
	Profile string `json:"profile"`
	PixFmt  string `json:"pixFmt"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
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
// 8-bit H.264 in 4:2:0. Such a stream is remuxed, never re-encoded.
func (i *Info) CanCopyVideo() bool {
	return i.Video.Codec == "h264" && (i.Video.PixFmt == "yuv420p" || i.Video.PixFmt == "yuvj420p")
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
		Width       int               `json:"width"`
		Height      int               `json:"height"`
		Channels    int               `json:"channels"`
		Tags        map[string]string `json:"tags"`
		Disposition map[string]int    `json:"disposition"`
	} `json:"streams"`
}

// Probe reads path's streams and keyframes.
func (t *Tools) Probe(ctx context.Context, path string) (*Info, error) {
	out, err := t.run(ctx, t.FFprobe, "-v", "error", "-print_format", "json", "-show_format", "-show_streams", path)
	if err != nil {
		return nil, err
	}
	var p probeOutput
	if err := json.Unmarshal(out, &p); err != nil {
		return nil, fmt.Errorf("ffprobe output: %w", err)
	}
	info := &Info{Container: p.Format.FormatName, Video: Video{Index: -1}}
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
				Width: s.Width, Height: s.Height}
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
		return nil, fmt.Errorf("no video stream in %s", filepath.Base(path))
	}
	if info.Keyframes, err = t.keyframes(ctx, path, info.Video.Index); err != nil {
		return nil, err
	}
	return info, nil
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
