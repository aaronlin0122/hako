package media

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
)

// Variant is one rendition of an HLS stream.
type Variant struct {
	// Name is "src" for the original video, else the height, e.g. "720".
	Name   string
	Width  int
	Height int
	// Bitrate is the video bitrate in bits per second.
	Bitrate int
	// Copy remuxes the original video instead of encoding it.
	Copy bool
}

const (
	transcodeSegment = 6.0 // seconds per transcoded segment
	minCopySegment   = 4.0 // shortest remuxed segment, cut at keyframes
	audioBitrate     = 160_000
)

var ladder = []struct{ height, bitrate int }{
	{1080, 6_000_000},
	{720, 3_000_000},
	{480, 1_200_000},
}

// Ladder lists the renditions offered for a file, best first: the original
// video when browsers can decode it, then smaller encodes for slower links.
func Ladder(info *Info) []Variant {
	var vs []Variant
	srcH := info.Video.Height
	// A copied stream is cut at keyframes, so without them it cannot be.
	if info.CanCopyVideo() && len(info.Keyframes) > 0 {
		br := info.Bitrate - audioBitrate
		if br <= 0 {
			br = 8_000_000
		}
		vs = append(vs, Variant{Name: "src", Width: info.Video.Width, Height: srcH, Bitrate: br, Copy: true})
	}
	for _, l := range ladder {
		h := min(l.height, srcH)
		if (len(vs) > 0 && h >= vs[len(vs)-1].Height) || h <= 0 {
			continue
		}
		vs = append(vs, Variant{Name: strconv.Itoa(h), Width: evenWidth(info, h), Height: h, Bitrate: l.bitrate})
	}
	return vs
}

// FindVariant returns the named rendition of info's ladder.
func FindVariant(info *Info, name string) (Variant, bool) {
	for _, v := range Ladder(info) {
		if v.Name == name {
			return v, true
		}
	}
	return Variant{}, false
}

func evenWidth(info *Info, h int) int {
	if info.Video.Height <= 0 {
		return h * 16 / 9
	}
	return int(math.Round(float64(info.Video.Width)*float64(h)/float64(info.Video.Height)/2)) * 2
}

// Boundaries are the start times of v's segments, on the file's clock. A
// remuxed stream can only cut at keyframes, so its segments start at the
// first keyframe at least minCopySegment after the previous start; an
// encoded stream places a keyframe every transcodeSegment seconds.
func Boundaries(info *Info, v Variant) []float64 {
	end := info.StartTime + info.Duration
	if !v.Copy || len(info.Keyframes) == 0 {
		var bs []float64
		for t := info.StartTime; t < end-0.5 || len(bs) == 0; t += transcodeSegment {
			bs = append(bs, t)
		}
		return bs
	}
	bs := []float64{info.Keyframes[0]}
	for _, k := range info.Keyframes[1:] {
		if k-bs[len(bs)-1] >= minCopySegment && k < end-0.5 {
			bs = append(bs, k)
		}
	}
	return bs
}

// MasterPlaylist lists the renditions, with sound if withAudio. query is
// appended to every URI so the chosen audio track travels with each request.
func MasterPlaylist(info *Info, withAudio bool, query string) string {
	var b strings.Builder
	b.WriteString("#EXTM3U\n#EXT-X-VERSION:3\n")
	codecs, audio := "avc1.640028", 0
	if withAudio {
		codecs, audio = codecs+",mp4a.40.2", audioBitrate
	}
	for _, v := range Ladder(info) {
		fmt.Fprintf(&b, "#EXT-X-STREAM-INF:BANDWIDTH=%d,RESOLUTION=%dx%d,CODECS=\"%s\",NAME=\"%s\"\n%s/index.m3u8%s\n",
			v.Bitrate+audio, v.Width, v.Height, codecs, v.Name, v.Name, query)
	}
	return b.String()
}

// MediaPlaylist lists v's segments as a complete VOD playlist.
func MediaPlaylist(info *Info, v Variant, query string) string {
	bs := Boundaries(info, v)
	end := info.StartTime + info.Duration
	var body strings.Builder
	longest := 0.0
	for i, start := range bs {
		next := end
		if i+1 < len(bs) {
			next = bs[i+1]
		}
		d := max(next-start, 0.001)
		longest = max(longest, d)
		fmt.Fprintf(&body, "#EXTINF:%.3f,\n%d.ts%s\n", d, i, query)
	}
	return fmt.Sprintf("#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-PLAYLIST-TYPE:VOD\n#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:0\n%s#EXT-X-ENDLIST\n",
		int(math.Ceil(longest)), body.String())
}

// segmentArgs are the ffmpeg arguments that write v's segments from index
// first onward into dir as <n>.ts, reporting each finished segment on
// standard output.
//
// Timestamps keep the file's clock (-copyts), so segments from different
// runs line up when a seek restarts ffmpeg. The segment muxer measures cut
// times from where the run starts.
func (t *Tools) segmentArgs(src string, info *Info, v Variant, audio int, first int, dir string) []string {
	bs := Boundaries(info, v)
	start := bs[first]
	args := []string{"-v", "error", "-nostdin", "-y"}
	if !v.Copy && t.Encoder == "h264_nvenc" {
		// Decode on the card where it can; ffmpeg falls back to the CPU for
		// codecs the card does not decode.
		args = append(args, "-hwaccel", "cuda")
	}
	args = append(args, "-copyts", "-avoid_negative_ts", "disabled")
	if first > 0 {
		args = append(args, "-ss", ftoa(start-info.StartTime))
	}
	args = append(args, "-i", src, "-map", "0:"+strconv.Itoa(info.Video.Index))
	if audio >= 0 {
		args = append(args, "-map", "0:"+strconv.Itoa(audio))
	}
	args = append(args, "-sn", "-dn")

	var cuts []string
	if v.Copy {
		// A seek lands on an earlier keyframe; drop what comes before this
		// segment's own keyframe. Each cut time sits halfway between the
		// segment's keyframe and the one before it.
		bsf := "h264_mp4toannexb"
		if first > 0 {
			bsf += fmt.Sprintf(`,noise=drop=lt(pts*tb\,%s)`, ftoa(start-0.005))
		}
		args = append(args, "-c:v", "copy", "-bsf:v", bsf)
		for _, b := range bs[first+1:] {
			cuts = append(cuts, ftoa((b+prevKeyframe(info.Keyframes, b))/2-start))
		}
	} else {
		filter := "format=yuv420p"
		if v.Height < info.Video.Height {
			filter = fmt.Sprintf("scale=%d:%d,format=yuv420p", v.Width, v.Height)
		}
		if info.Video.Interlaced() {
			// One frame per frame, so the timing stays the file's.
			filter = "bwdif=mode=send_frame," + filter
		}
		// Keep every frame at its own time: left to itself, ffmpeg makes
		// the segment muxer's output constant-rate at the file's nominal
		// rate, and drops the frames of a 60 fps stretch in a 24 fps file.
		args = append(args, "-vf", filter, "-fps_mode", "vfr", "-enc_time_base:v", "demux")
		args = append(args, t.encoderArgs(v.Bitrate)...)
		args = append(args, "-force_key_frames", fmt.Sprintf("expr:gte(t,n_forced*%g)", transcodeSegment))
		for _, b := range bs[first+1:] {
			cuts = append(cuts, ftoa(b-transcodeSegment/2-start))
		}
	}
	if len(cuts) == 0 {
		cuts = []string{"999999"}
	}
	if audio >= 0 {
		args = append(args, "-c:a", "aac", "-ac", "2", "-b:a", strconv.Itoa(audioBitrate))
	}
	return append(args, "-avoid_negative_ts", "disabled",
		"-f", "segment", "-segment_format", "mpegts",
		"-segment_times", strings.Join(cuts, ","), "-segment_start_number", strconv.Itoa(first),
		"-segment_list", "pipe:1", "-segment_list_type", "csv",
		filepath.Join(dir, "%d.ts"))
}

func (t *Tools) encoderArgs(bitrate int) []string {
	rate := func(f float64) string { return strconv.Itoa(int(float64(bitrate) * f)) }
	if t.Encoder == "h264_nvenc" {
		return []string{"-c:v", "h264_nvenc", "-preset", "p4", "-rc", "vbr", "-b:v", rate(1), "-maxrate", rate(1.5),
			"-bufsize", rate(2), "-profile:v", "high", "-no-scenecut", "1", "-forced-idr", "1", "-g", "9999"}
	}
	return []string{"-c:v", "libx264", "-preset", "veryfast", "-b:v", rate(1), "-maxrate", rate(1.5),
		"-bufsize", rate(2), "-profile:v", "high", "-sc_threshold", "0", "-g", "9999"}
}

// prevKeyframe is the last keyframe before t, or t if there is none.
func prevKeyframe(keys []float64, t float64) float64 {
	prev := t
	for _, k := range keys {
		if k >= t {
			break
		}
		prev = k
	}
	return prev
}
