package media

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/audioprint"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
)

const testASS = `[Script Info]
ScriptType: v4.00+

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Default,Noto Sans TC,48,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,2,0,2,10,10,30,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:01.00,0:00:05.00,Default,,0,0,0,,{\fad(300,300)}第一句字幕
`

const testChapters = `;FFMETADATA1
[CHAPTER]
TIMEBASE=1/1000
START=0
END=4000
title=Prologue
[CHAPTER]
TIMEBASE=1/1000
START=4000
END=13000
title=Opening
[CHAPTER]
TIMEBASE=1/1000
START=13000
END=30000
title=Part A
`

var (
	fixtureOnce sync.Once
	fixtureDir  string
	fixtureErr  error
)

// fixtures builds, once per test run, a 30-second H.264 mkv with irregular
// keyframes, chapters, a FLAC track, an ASS track and an attached font, and an HEVC
// 10-bit mkv the browser cannot decode.
func fixtures(t *testing.T) (*Tools, string) {
	t.Helper()
	tools, err := FindTools(t.Context())
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	fixtureOnce.Do(func() {
		fixtureDir, fixtureErr = os.MkdirTemp("", "hako-media-*")
		if fixtureErr != nil {
			return
		}
		dir := fixtureDir
		ass := filepath.Join(dir, "sub.ass")
		font := filepath.Join(dir, "Test Font.ttf")
		if fixtureErr = os.WriteFile(ass, []byte(testASS), 0o644); fixtureErr != nil {
			return
		}
		if fixtureErr = os.WriteFile(font, []byte("not really a font"), 0o644); fixtureErr != nil {
			return
		}
		chapters := filepath.Join(dir, "chapters.txt")
		if fixtureErr = os.WriteFile(chapters, []byte(testChapters), 0o644); fixtureErr != nil {
			return
		}
		run := func(args ...string) error {
			out, err := exec.Command(tools.FFmpeg, append([]string{"-v", "error", "-y"}, args...)...).CombinedOutput()
			if err != nil {
				return &exec.ExitError{Stderr: out}
			}
			return nil
		}
		fixtureErr = run("-f", "lavfi", "-i", "testsrc2=size=320x180:rate=24000/1001:duration=30",
			"-f", "lavfi", "-i", "sine=f=440:duration=30", "-i", ass, "-i", chapters,
			"-map", "0:v", "-map", "1:a", "-map", "2:s", "-map_chapters", "3",
			"-c:v", "libx264", "-preset", "ultrafast", "-g", "300", "-sc_threshold", "0",
			"-force_key_frames", "0,2.3,4.1,9.7,13,15.5,21,22.2,27", "-pix_fmt", "yuv420p",
			"-c:a", "flac", "-c:s", "ass", "-metadata:s:a:0", "language=jpn",
			"-metadata:s:s:0", "language=chi", "-metadata:s:s:0", "title=繁中",
			"-attach", font, "-metadata:s:t", "mimetype=font/ttf",
			filepath.Join(dir, "h264.mkv"))
		if fixtureErr != nil {
			return
		}
		fixtureErr = run("-f", "lavfi", "-i", "testsrc2=size=640x360:rate=24:duration=20",
			"-f", "lavfi", "-i", "sine=f=330:duration=20",
			"-c:v", "libx265", "-preset", "ultrafast", "-pix_fmt", "yuv420p10le", "-x265-params", "log-level=error",
			"-c:a", "ac3", filepath.Join(dir, "hevc.mkv"))
	})
	if fixtureErr != nil {
		t.Fatalf("fixtures: %v", fixtureErr)
	}
	return tools, fixtureDir
}

func TestProbe(t *testing.T) {
	tools, dir := fixtures(t)
	info, err := tools.Probe(t.Context(), filepath.Join(dir, "h264.mkv"))
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(info.Duration-30) > 0.5 || info.Video.Codec != "h264" || info.Video.Width != 320 {
		t.Errorf("info = %+v", info)
	}
	if !info.CanCopyVideo() || info.CanPlayDirectly() {
		t.Errorf("h264 mkv: copy %v direct %v, want true false", info.CanCopyVideo(), info.CanPlayDirectly())
	}
	if len(info.Audio) != 1 || info.Audio[0].Codec != "flac" || info.Audio[0].Language != "jpn" {
		t.Errorf("audio = %+v", info.Audio)
	}
	if len(info.Subtitles) != 1 || info.Subtitles[0].Title != "繁中" {
		t.Errorf("subtitles = %+v", info.Subtitles)
	}
	if len(info.Fonts) != 1 || info.Fonts[0].Filename != "Test Font.ttf" {
		t.Errorf("fonts = %+v", info.Fonts)
	}
	if len(info.Chapters) != 3 || info.Chapters[1] != (Chapter{Start: 4, End: 13, Title: "Opening"}) {
		t.Errorf("chapters = %+v", info.Chapters)
	}
	if info.Stale() || info.Video.Interlaced() {
		t.Errorf("fresh info: stale %v, interlaced %v (%q)", info.Stale(), info.Video.Interlaced(), info.Video.FieldOrder)
	}
	old := *info
	old.Chapters, old.Video.FieldOrder = nil, ""
	if !old.Stale() {
		t.Error("info without chapters and field order is not stale")
	}
	if err := tools.FillIn(t.Context(), filepath.Join(dir, "h264.mkv"), &old); err != nil || len(old.Chapters) != 3 ||
		old.Video.FieldOrder != info.Video.FieldOrder || old.Stale() {
		t.Errorf("FillIn = %+v, %q, %v", old.Chapters, old.Video.FieldOrder, err)
	}
	want := []float64{0, 2.3, 4.1, 9.7, 13, 15.5, 21, 22.2, 27}
	if len(info.Keyframes) != len(want) {
		t.Fatalf("keyframes = %v", info.Keyframes)
	}
	for i, k := range info.Keyframes {
		if math.Abs(k-want[i]) > 0.05 {
			t.Errorf("keyframe %d = %v, want about %v", i, k, want[i])
		}
	}

	hevc, err := tools.Probe(t.Context(), filepath.Join(dir, "hevc.mkv"))
	if err != nil {
		t.Fatal(err)
	}
	if hevc.CanCopyVideo() {
		t.Error("10-bit HEVC must be encoded")
	}
	if hevc.Chapters == nil || len(hevc.Chapters) != 0 {
		t.Errorf("no chapters must be empty, not nil: %#v", hevc.Chapters)
	}
}

func TestInterlaced(t *testing.T) {
	tools, _ := fixtures(t)
	src := filepath.Join(t.TempDir(), "tv.mkv")
	if _, err := tools.run(t.Context(), tools.FFmpeg, "-v", "error", "-nostdin", "-f", "lavfi", "-t", "2",
		"-i", "testsrc2=size=320x240:rate=25", "-vf", "setfield=tff", "-c:v", "libx264", "-flags", "+ildct+ilme", src); err != nil {
		t.Fatal(err)
	}
	info, err := tools.Probe(t.Context(), src)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Video.Interlaced() || info.CanCopyVideo() {
		t.Fatalf("field order %q: interlaced %v, copied %v", info.Video.FieldOrder, info.Video.Interlaced(), info.CanCopyVideo())
	}
	vs := Ladder(info)
	if len(vs) == 0 || vs[0].Copy {
		t.Fatalf("ladder = %+v", vs)
	}
	if args := strings.Join(tools.segmentArgs(src, info, vs[0], -1, 0, t.TempDir()), " "); !strings.Contains(args, "bwdif") {
		t.Errorf("no deinterlacing in %s", args)
	}
}

func TestLadderAndBoundaries(t *testing.T) {
	info := &Info{Duration: 30, Bitrate: 2_000_000, Video: Video{Codec: "h264", PixFmt: "yuv420p", Width: 1920, Height: 1080},
		Keyframes: []float64{0, 2.3, 4.1, 9.7, 13, 15.5, 21, 22.2, 27, 29.8}}
	var names []string
	for _, v := range Ladder(info) {
		names = append(names, v.Name+":"+strconv.Itoa(v.Width))
	}
	if got := strings.Join(names, " "); got != "src:1920 720:1280 480:854" {
		t.Errorf("ladder = %s", got)
	}
	src, _ := FindVariant(info, "src")
	if got := Boundaries(info, src); !equalish(got, []float64{0, 4.1, 9.7, 13.0 + 2.5, 21, 27}) {
		t.Errorf("copy boundaries = %v", got)
	}
	enc, _ := FindVariant(info, "720")
	if got := Boundaries(info, enc); !equalish(got, []float64{0, 6, 12, 18, 24}) {
		t.Errorf("encode boundaries = %v", got)
	}

	// Without keyframes a copied stream cannot be cut, so it is not offered.
	bare := *info
	bare.Keyframes = nil
	if v := Ladder(&bare)[0]; v.Copy {
		t.Errorf("no keyframes: first rendition %+v", v)
	}

	info.Video.Codec = "hevc"
	names = nil
	for _, v := range Ladder(info) {
		names = append(names, v.Name)
	}
	if got := strings.Join(names, " "); got != "1080 720 480" {
		t.Errorf("hevc ladder = %s", got)
	}
	if m := MasterPlaylist(info, false, ""); strings.Contains(m, "mp4a") || !strings.Contains(m, "BANDWIDTH=3000000,") {
		t.Errorf("silent master playlist:\n%s", m)
	}
	pl := MediaPlaylist(info, Ladder(info)[0], "?audio=1")
	if !strings.Contains(pl, "#EXTINF:6.000,\n0.ts?audio=1\n") || !strings.HasSuffix(pl, "4.ts?audio=1\n#EXT-X-ENDLIST\n") {
		t.Errorf("playlist:\n%s", pl)
	}
}

func equalish(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Abs(a[i]-b[i]) > 0.01 {
			return false
		}
	}
	return true
}

// TestStreamSeek plays the start of each rendition, then seeks: segments
// from the restarted ffmpeg must start where the playlist says, decode
// cleanly, and keep the file's clock.
// A session dropped for being idle deletes its folder a moment later; a
// new session for the same stream must not lose its segments to that.
func TestStreamReopenAfterDrop(t *testing.T) {
	tools, dir := fixtures(t)
	src := filepath.Join(dir, "h264.mkv")
	info, err := tools.Probe(t.Context(), src)
	if err != nil {
		t.Fatal(err)
	}
	st, err := NewStreamer(tools, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	source := StreamSource{Key: "k", Path: src, Info: info, Variant: Ladder(info)[0], Audio: info.Audio[0].Index}
	if _, err := st.Segment(t.Context(), source, 0); err != nil {
		t.Fatal(err)
	}
	st.mu.Lock()
	for key, ss := range st.sessions {
		st.drop(key, ss)
	}
	st.mu.Unlock()
	path, err := st.Segment(t.Context(), source, 0)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2500 * time.Millisecond)
	if _, err := os.Stat(path); err != nil {
		t.Errorf("segment of the reopened session is gone: %v", err)
	}
}

// Two viewers far apart in one stream each get their own run: neither
// stops the other's, and old segments go once nobody asks for them.
func TestStreamTwoViewers(t *testing.T) {
	tools, dir := fixtures(t)
	tools.Encoder = "libx264"
	src := filepath.Join(dir, "hevc.mkv")
	info, err := tools.Probe(t.Context(), src)
	if err != nil {
		t.Fatal(err)
	}
	st, err := NewStreamer(tools, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	v := Ladder(info)[0]
	last := len(Boundaries(info, v)) - 1
	source := StreamSource{Key: "k", Path: src, Info: info, Variant: v, Audio: info.Audio[0].Index}
	var wg sync.WaitGroup
	for _, order := range [][]int{{0, 1, 2, 0, 1}, {last, last - 1, last, last - 1, last}} {
		wg.Go(func() {
			for _, i := range order {
				if _, err := st.Segment(t.Context(), source, i); err != nil {
					t.Errorf("segment %d: %v", i, err)
				}
			}
		})
	}
	wg.Wait()
	st.mu.Lock()
	var ss *session
	for _, one := range st.sessions {
		ss = one
	}
	if ss.started > 4 {
		t.Errorf("%d runs started for two viewers", ss.started)
	}
	old := ss.done[0].path
	ss.done[0].used = time.Now().Add(-time.Hour)
	st.mu.Unlock()

	st.tidy(time.Now())
	st.mu.Lock()
	_, kept := ss.done[0]
	st.mu.Unlock()
	if _, err := os.Stat(old); kept || err == nil {
		t.Errorf("unused segment kept: %v %v", kept, err)
	}
	if path, err := st.Segment(t.Context(), source, 0); err != nil || path == old {
		t.Errorf("segment asked again: %s %v", path, err)
	}
}

func TestStreamSeek(t *testing.T) {
	tools, dir := fixtures(t)
	tools.Encoder = "libx264"
	for _, file := range []string{"h264.mkv", "hevc.mkv"} {
		src := filepath.Join(dir, file)
		info, err := tools.Probe(t.Context(), src)
		if err != nil {
			t.Fatal(err)
		}
		st, err := NewStreamer(tools, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		v := Ladder(info)[0]
		bs := Boundaries(info, v)
		source := StreamSource{Key: file, Path: src, Info: info, Variant: v, Audio: info.Audio[0].Index}
		for _, i := range []int{0, 1, len(bs) - 2, len(bs) - 1, 2} {
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			path, err := st.Segment(ctx, source, i)
			cancel()
			if err != nil {
				t.Fatalf("%s segment %d: %v", file, i, err)
			}
			first := firstVideoPTS(t, tools, path)
			// mpegts adds 1.4 s; encoders may shift the first frame by a frame or two.
			if got := first - 1.4; math.Abs(got-bs[i]) > 0.15 {
				t.Errorf("%s %s segment %d starts at %.3f, want %.3f", file, v.Name, i, got, bs[i])
			}
			if out, err := exec.Command(tools.FFmpeg, "-v", "error", "-i", path, "-f", "null", "-").CombinedOutput(); err != nil || len(out) > 0 {
				t.Errorf("%s segment %d does not decode cleanly: %v %s", file, i, err, out)
			}
		}
		if _, err := st.Segment(t.Context(), source, len(bs)); err != ErrSegmentRange {
			t.Errorf("past the end: %v", err)
		}
	}
}

func firstVideoPTS(t *testing.T, tools *Tools, path string) float64 {
	t.Helper()
	out, err := exec.Command(tools.FFprobe, "-v", "error", "-select_streams", "v", "-show_entries", "packet=pts_time",
		"-of", "csv=p=0", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	first := math.Inf(1)
	for _, l := range strings.Fields(string(out)) {
		if v, err := strconv.ParseFloat(strings.TrimSuffix(l, ","), 64); err == nil {
			first = min(first, v)
		}
	}
	return first
}

func TestExtract(t *testing.T) {
	tools, dir := fixtures(t)
	src := filepath.Join(dir, "h264.mkv")
	info, err := tools.Probe(t.Context(), src)
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()

	sub := filepath.Join(out, "s.ass")
	if err := tools.SubtitleFromStream(t.Context(), src, info.Subtitles[0], sub); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(sub); !strings.Contains(string(b), "第一句字幕") {
		t.Errorf("embedded subtitle:\n%s", b)
	}

	// An embedded SRT in GBK, which ffmpeg refuses to decode.
	gbkSRT, _ := simplifiedchinese.GBK.NewEncoder().String("1\n00:00:01,000 --> 00:00:02,000\n简体中文字幕\n")
	os.WriteFile(filepath.Join(out, "gbk.srt"), []byte(gbkSRT), 0o644)
	withGBK := filepath.Join(out, "gbk.mkv")
	if _, err := tools.run(t.Context(), tools.FFmpeg, "-v", "error", "-nostdin", "-i", src, "-i", filepath.Join(out, "gbk.srt"),
		"-map", "0:v", "-map", "1", "-c", "copy", withGBK); err != nil {
		t.Fatal(err)
	}
	gbkInfo, err := tools.Probe(t.Context(), withGBK)
	if err != nil || len(gbkInfo.Subtitles) != 1 {
		t.Fatalf("Probe(gbk.mkv) = %+v, %v", gbkInfo, err)
	}
	if err := tools.SubtitleFromStream(t.Context(), withGBK, gbkInfo.Subtitles[0], filepath.Join(out, "gbk-embedded.ass")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "gbk-embedded.ass")); !strings.Contains(string(b), "简体中文字幕") {
		t.Errorf("GBK embedded srt:\n%s", b)
	}

	srt := filepath.Join(out, "ext.srt")
	big5, _ := traditionalchinese.Big5.NewEncoder().String("1\n00:00:01,000 --> 00:00:02,000\n繁體中文字幕\n")
	os.WriteFile(srt, []byte(big5), 0o644)
	if err := tools.SubtitleFromSRT(t.Context(), srt, filepath.Join(out, "ext.ass")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "ext.ass")); !strings.Contains(string(b), "繁體中文字幕") {
		t.Errorf("Big5 srt:\n%s", b)
	}

	gbk, _ := simplifiedchinese.GBK.NewEncoder().String(testASS)
	os.WriteFile(filepath.Join(out, "gbk.ass"), []byte(gbk), 0o644)
	if err := ASSFromFile(filepath.Join(out, "gbk.ass"), filepath.Join(out, "gbk.utf8.ass")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "gbk.utf8.ass")); !strings.Contains(string(b), "第一句字幕") {
		t.Errorf("GBK ass:\n%s", b)
	}

	if err := tools.ExtractFonts(t.Context(), src, info.Fonts, filepath.Join(out, "fonts")); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(out, "fonts", FontFileName(info.Fonts[0]))); err != nil || string(b) != "not really a font" {
		t.Errorf("font: %q %v", b, err)
	}

	if err := tools.Thumbnail(t.Context(), src, info, 160, filepath.Join(out, "thumb.jpg")); err != nil {
		t.Fatal(err)
	}
	sb := filepath.Join(out, "storyboard")
	if err := tools.Storyboard(t.Context(), src, info, sb); err != nil {
		t.Fatal(err)
	}
	vtt, _ := os.ReadFile(filepath.Join(sb, "storyboard.vtt"))
	if !strings.Contains(string(vtt), "00:00:20.000 --> 00:00:30.000\n0.jpg#xywh=640,0,320,180") {
		t.Errorf("storyboard.vtt:\n%s", vtt)
	}
	if _, err := os.Stat(filepath.Join(sb, "0.jpg")); err != nil {
		t.Error(err)
	}
}

func TestToUTF8(t *testing.T) {
	want := "對話：這是字幕"
	gbk, _ := simplifiedchinese.GBK.NewEncoder().String("对话：这是字幕")
	big5, _ := traditionalchinese.Big5.NewEncoder().String(want)
	u16, _ := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder().String(want)
	for name, tc := range map[string]struct{ in, want string }{
		"utf8":     {want, want},
		"utf8 bom": {"\xEF\xBB\xBF" + want, want},
		"utf16":    {u16, want},
		"gbk":      {gbk, "对话：这是字幕"},
		"big5":     {big5, want},
		// One broken byte in a long UTF-8 file is lost, not the whole file.
		"utf8 cut": {strings.Repeat(want, 3) + "\xE5" + want, strings.Repeat(want, 3) + "\uFFFD" + want},
	} {
		if got := string(ToUTF8([]byte(tc.in))); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

func TestFontFileName(t *testing.T) {
	for in, want := range map[string]string{
		"A.ttf":           "3-A.ttf",
		"../../evil.ttf":  "3-evil.ttf",
		`C:\fonts\b?.otf`: "3-b_.otf",
		"":                "3-font",
	} {
		if got := FontFileName(Font{Index: 3, Filename: in}); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

func TestAudioPrintFromAnywhere(t *testing.T) {
	tools, _ := fixtures(t)
	src := filepath.Join(t.TempDir(), "noise.mka")
	out, err := exec.Command(tools.FFmpeg, "-v", "error", "-f", "lavfi", "-i", "anoisesrc=d=30:c=pink:r=44100:a=0.3:s=7",
		"-c:a", "flac", src).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg: %v: %s", err, out)
	}
	whole, err := tools.AudioPrint(t.Context(), src, 0, 0, 30)
	if err != nil {
		t.Fatal(err)
	}
	part, err := tools.AudioPrint(t.Context(), src, 0, 5, 20)
	if err != nil {
		t.Fatal(err)
	}
	m, ok := audioprint.Longest(whole, part, audioprint.Frames(15))
	if !ok {
		t.Fatal("the part is not found in the whole")
	}
	if start, end := m.SpanA(); math.Abs(start-5) > 0.3 || math.Abs(end-25) > 0.3 {
		t.Fatalf("the part found at %.2f–%.2fs, want 5–25", start, end)
	}
}

// A run a seek left behind can make room soon; one a viewer follows cannot.
func TestRunIdle(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		r    run
		idle bool
	}{
		{run{want: 10, newest: 20, wanted: now.Add(-3 * time.Second)}, true},  // ahead and quiet
		{run{want: 10, newest: 11, wanted: now.Add(-3 * time.Second)}, false}, // catching up
		{run{want: 10, newest: 11, wanted: now.Add(-time.Minute)}, true},      // forgotten
		{run{want: 10, newest: 20, wanted: now.Add(-3 * time.Second), waiters: 1}, false},
	} {
		if got := c.r.idle(now); got != c.idle {
			t.Errorf("%+v: idle %v", c.r, got)
		}
	}
}

// A viewer's third run stops their oldest one nobody waits on; another
// viewer's runs are left alone.
func TestRunsPerViewer(t *testing.T) {
	now := time.Now()
	mk := func(viewer string, wanted time.Duration, waiters int) *run {
		return &run{viewer: viewer, wanted: now.Add(-wanted), waiters: waiters, cancel: func() {}}
	}
	old, newer, waited, other := mk("a", time.Minute, 0), mk("a", time.Second, 0), mk("a", 2*time.Minute, 1), mk("b", time.Hour, 0)
	s := &Streamer{sessions: map[string]*session{"k": {runs: []*run{old, newer, other}}}}
	if !s.makeRoomFor("a") || !old.stopped || newer.stopped || other.stopped {
		t.Errorf("stopped: old %v, newer %v, other viewer's %v", old.stopped, newer.stopped, other.stopped)
	}
	if !s.makeRoomFor("b") {
		t.Error("a viewer with one run may not start another")
	}
	// Both of a's runs have someone waiting: a has to wait too.
	newer.waiters = 1
	s.sessions["k"].runs = []*run{newer, waited, other}
	if s.makeRoomFor("a") || newer.stopped || waited.stopped {
		t.Error("a run someone waits on was stopped")
	}
}

// Guests together leave a run for those signed in: past MaxRunning-1 the
// oldest guest run nobody waits on stops, and with none such a guest waits.
func TestRunsForGuests(t *testing.T) {
	now := time.Now()
	mk := func(viewer string, wanted time.Duration, waiters int) *run {
		return &run{viewer: viewer, wanted: now.Add(-wanted), waiters: waiters, cancel: func() {}}
	}
	g1, g2, user := mk(GuestPrefix+"1", time.Minute, 0), mk(GuestPrefix+"2", time.Second, 1), mk("user:1", time.Hour, 0)
	s := &Streamer{MaxRunning: 3, sessions: map[string]*session{"k": {runs: []*run{g1, g2, user}}}}
	if !s.makeRoomForGuests("user:2", now) || g1.stopped {
		t.Error("one signed in was held back by guests")
	}
	if !s.makeRoomForGuests(GuestPrefix+"3", now) || !g1.stopped || g2.stopped || user.stopped {
		t.Errorf("stopped: g1 %v, g2 %v, user %v", g1.stopped, g2.stopped, user.stopped)
	}
	g1.stopped, g1.waiters = false, 1
	if s.makeRoomForGuests(GuestPrefix+"3", now) {
		t.Error("a guest started a run past the guests' share")
	}
	g1.waiters, g1.wanted = 0, now.Add(-5*time.Second)
	if s.makeRoomForGuests(GuestPrefix+"3", now) || g1.stopped {
		t.Error("a guest took the run another guest still watches")
	}
}
