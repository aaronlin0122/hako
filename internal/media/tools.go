// Package media runs ffmpeg and ffprobe: it reads what a video file holds,
// pulls out its subtitles, fonts and preview images, and turns it into an
// HLS stream the browser can play.
package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/child"
)

// ErrNoFFmpeg means ffmpeg.exe and ffprobe.exe were not found.
var ErrNoFFmpeg = apperr.New(apperr.Unavailable, "no_ffmpeg")

// ErrBadFile is a file ffmpeg reads but that holds nothing to play: no
// video, or no length.
var ErrBadFile = errors.New("not a playable video")

// ErrTooLong is a run stopped at maxRun: the PC was slow, not the file
// broken, as far as anyone can tell.
var ErrTooLong = errors.New("ran too long")

// Tools are the ffmpeg programs and the H.264 encoder they use.
type Tools struct {
	FFmpeg  string
	FFprobe string
	// Encoder is h264_nvenc when an NVIDIA card can encode, else libx264.
	Encoder string
}

// FindTools looks for ffmpeg and ffprobe next to hako's own executable,
// then on PATH, and picks the encoder. It returns ErrNoFFmpeg if either
// program is missing.
func FindTools(ctx context.Context) (*Tools, error) {
	t := &Tools{FFmpeg: findProgram("ffmpeg"), FFprobe: findProgram("ffprobe")}
	if t.FFmpeg == "" || t.FFprobe == "" {
		return nil, ErrNoFFmpeg
	}
	t.Encoder = "libx264"
	if t.canEncode(ctx, "h264_nvenc") {
		t.Encoder = "h264_nvenc"
	}
	return t, nil
}

// Version runs `ffmpeg -version` and returns the version it names, e.g.
// "n9.1-3-gabc1234"; "" if it does not run.
func Version(ffmpeg string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg, "-version")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(string(out), "\n")
	if f := strings.Fields(line); len(f) >= 3 && f[0] == "ffmpeg" && f[1] == "version" {
		return f[2]
	}
	return ""
}

func findProgram(name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return ""
}

// canEncode encodes a tenth of a second of blank video with encoder.
func (t *Tools) canEncode(ctx context.Context, encoder string) bool {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	_, err := t.run(ctx, t.FFmpeg, "-v", "error", "-f", "lavfi", "-i", "color=s=256x256:d=0.1",
		"-c:v", encoder, "-f", "null", "-")
	return err == nil
}

// maxRun is the longest one run may take. Reading a whole long episode on a
// slow PC takes minutes; a file that makes ffmpeg hang would otherwise hold
// up every job queued after it.
const maxRun = 30 * time.Minute

// run runs a program and returns its standard output. A failure carries
// the last lines ffmpeg wrote to standard error.
func (t *Tools) run(ctx context.Context, prog string, args ...string) ([]byte, error) {
	limited, cancel := context.WithTimeout(ctx, maxRun)
	defer cancel()
	cmd := exec.CommandContext(limited, prog, args...)
	hideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := runChild(cmd); err != nil {
		// Killed at the limit, it exits with an error like a broken file's.
		if ctx.Err() == nil && errors.Is(limited.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("%s: %w (%v)", filepath.Base(prog), ErrTooLong, maxRun)
		}
		return nil, fmt.Errorf("%s: %w: %s", filepath.Base(prog), err, lastLines(stderr.String(), 3))
	}
	return stdout.Bytes(), nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}

// runChild runs cmd as child.Start starts it.
func runChild(cmd *exec.Cmd) error {
	if err := child.Start(cmd, 0); err != nil {
		return err
	}
	return cmd.Wait()
}
