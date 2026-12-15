package media

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/aaronlin0122/hako/internal/atomicfile"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
)

// SubtitleFromStream writes subtitle track tr of src to dst as ASS. A
// track ffmpeg cannot decode, as an SRT or ASS stored in GBK or Big5 is,
// is copied out as it is and decoded here instead.
func (t *Tools) SubtitleFromStream(ctx context.Context, src string, tr Track, dst string) error {
	input := []string{"-i", src, "-map", "0:" + strconv.Itoa(tr.Index)}
	err := t.toASS(ctx, dst, nil, input...)
	if err == nil {
		return nil
	}
	format := map[string]string{"subrip": "srt", "text": "srt", "ass": "ass", "ssa": "ass"}[tr.Codec]
	if format == "" {
		return err
	}
	raw, copyErr := t.run(ctx, t.FFmpeg, append(append([]string{"-v", "error", "-nostdin"}, input...),
		"-c:s", "copy", "-f", format, "pipe:1")...)
	if copyErr != nil || len(raw) == 0 {
		return err
	}
	if format == "ass" {
		return atomicfile.Write(dst, ToUTF8(raw))
	}
	return t.toASS(ctx, dst, ToUTF8(raw), "-f", "srt", "-i", "pipe:0")
}

// SubtitleFromSRT converts an external .srt file to UTF-8 ASS at dst.
// Fansub files often come in UTF-16, GBK or Big5.
func (t *Tools) SubtitleFromSRT(ctx context.Context, src, dst string) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return t.toASS(ctx, dst, ToUTF8(raw), "-f", "srt", "-i", "pipe:0")
}

// ASSFromFile copies an external .ass or .ssa file to dst as UTF-8. It
// needs no ffmpeg.
func ASSFromFile(src, dst string) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return atomicfile.Write(dst, ToUTF8(raw))
}

func (t *Tools) toASS(ctx context.Context, dst string, stdin []byte, input ...string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".part.ass"
	args := append([]string{"-v", "error", "-y"}, input...)
	args = append(args, "-c:s", "ass", tmp)
	cmd := exec.CommandContext(ctx, t.FFmpeg, args...)
	hideWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	if err := runChild(cmd); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("ffmpeg subtitle: %w: %s", err, lastLines(stderr.String(), 3))
	}
	return os.Rename(tmp, dst)
}

// ToUTF8 decodes subtitle text. A byte-order mark decides; text that is
// UTF-8 but for a few broken bytes stays, the broken bytes replaced;
// otherwise GB18030 and Big5 are tried and the one with fewer undecodable
// characters wins.
func ToUTF8(raw []byte) []byte {
	switch {
	case bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}):
		return raw[3:]
	case bytes.HasPrefix(raw, []byte{0xFF, 0xFE}), bytes.HasPrefix(raw, []byte{0xFE, 0xFF}):
		out, err := unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM).NewDecoder().Bytes(raw)
		if err == nil {
			return out
		}
	case mostlyUTF8(raw):
		return bytes.ToValidUTF8(raw, []byte("\uFFFD"))
	}
	best, bestBad := raw, math.MaxInt
	for _, enc := range []encoding.Encoding{simplifiedchinese.GB18030, traditionalchinese.Big5} {
		out, err := enc.NewDecoder().Bytes(raw)
		if err != nil {
			continue
		}
		if bad := bytes.Count(out, []byte("�")); bad < bestBad {
			best, bestBad = out, bad
		}
	}
	return best
}

// mostlyUTF8 reports whether raw reads as UTF-8 with at most a stray broken
// byte for every ten characters it has beyond ASCII. Text in GBK or Big5
// seldom forms a valid UTF-8 sequence, so it fails this.
func mostlyUTF8(raw []byte) bool {
	var wide, bad int
	for len(raw) > 0 {
		r, n := utf8.DecodeRune(raw)
		switch {
		case r == utf8.RuneError && n == 1:
			bad++
		case n > 1:
			wide++
		}
		raw = raw[n:]
	}
	return bad == 0 || wide >= 10*bad
}

// FontFileName is the name an attached font is saved under: its own file
// name, made safe, after its stream index so two fonts cannot collide.
func FontFileName(f Font) string {
	name := filepath.Base(strings.ReplaceAll(f.Filename, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	if name == "" || name == "." || name == ".." {
		name = "font"
	}
	return strconv.Itoa(f.Index) + "-" + name
}

// ExtractFonts saves the fonts attached to src into dir.
func (t *Tools) ExtractFonts(ctx context.Context, src string, fonts []Font, dir string) error {
	if len(fonts) == 0 {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	args := []string{"-v", "error", "-y"}
	for _, f := range fonts {
		args = append(args, "-dump_attachment:"+strconv.Itoa(f.Index), filepath.Join(dir, FontFileName(f)))
	}
	args = append(args, "-i", src, "-t", "0", "-f", "null", "-")
	_, err := t.run(ctx, t.FFmpeg, args...)
	return err
}

// Thumbnail saves one frame of src, width pixels wide, as a JPEG. The frame
// is a third of the way in, past the opening song.
func (t *Tools) Thumbnail(ctx context.Context, src string, info *Info, width int, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	at := info.Duration / 3
	tmp := dst + ".part.jpg"
	_, err := t.run(ctx, t.FFmpeg, "-v", "error", "-y", "-ss", ftoa(at), "-i", src, "-frames:v", "1",
		"-vf", fmt.Sprintf("scale=%d:-2", width), "-q:v", "3", tmp)
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// Storyboard tiles.
const (
	StoryboardInterval = 10 // seconds between frames
	storyboardCols     = 10
	storyboardRows     = 10
	storyboardWidth    = 320
)

// Storyboard writes the scrubbing previews for src into dir: sheets of
// 10×10 frames, one every ten seconds, named 0.jpg, 1.jpg, …, and
// storyboard.vtt pointing each ten seconds at its tile. The sheets are
// named relative to storyboard.vtt, so the same files serve every address
// the player loads them from, a share link's included.
func (t *Tools) Storyboard(ctx context.Context, src string, info *Info, dir string) error {
	if info.Duration <= 0 || info.Video.Width <= 0 {
		return fmt.Errorf("%w: unknown video size or length", ErrBadFile)
	}
	w := storyboardWidth
	h := int(math.Round(float64(w)*float64(info.Video.Height)/float64(info.Video.Width)/2)) * 2
	tmp := dir + ".part"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	// Decoding keyframes only is many times faster, and a preview a few
	// seconds off is still a good preview.
	_, err := t.run(ctx, t.FFmpeg, "-v", "error", "-y", "-skip_frame", "nokey", "-i", src, "-an", "-sn",
		"-vf", fmt.Sprintf("fps=1/%d,scale=%d:%d,tile=%dx%d", StoryboardInterval, w, h, storyboardCols, storyboardRows),
		"-fps_mode", "vfr", "-q:v", "3", "-start_number", "0", filepath.Join(tmp, "%d.jpg"))
	if err != nil {
		os.RemoveAll(tmp)
		return err
	}

	var vtt strings.Builder
	vtt.WriteString("WEBVTT\n")
	perSheet := storyboardCols * storyboardRows
	n := int(math.Ceil(info.Duration / StoryboardInterval))
	for i := range n {
		start := float64(i * StoryboardInterval)
		end := min(start+StoryboardInterval, info.Duration)
		tile := i % perSheet
		fmt.Fprintf(&vtt, "\n%s --> %s\n%s#xywh=%d,%d,%d,%d\n", vttTime(start), vttTime(end),
			strconv.Itoa(i/perSheet)+".jpg", tile%storyboardCols*w, tile/storyboardCols*h, w, h)
	}
	if err := os.WriteFile(filepath.Join(tmp, "storyboard.vtt"), []byte(vtt.String()), 0o644); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	return atomicfile.SwapDir(tmp, dir)
}

func vttTime(sec float64) string {
	ms := int64(math.Round(sec * 1000))
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3_600_000, ms/60_000%60, ms/1000%60, ms%1000)
}

func ftoa(f float64) string { return strconv.FormatFloat(f, 'f', 3, 64) }
