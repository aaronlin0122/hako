package app

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/media"
)

// TestStreamEpisode imports an mkv with a FLAC track, an ASS track, an
// attached font and a Big5 .srt next to it, and plays it the way the
// player does.
func TestStreamEpisode(t *testing.T) {
	tools, err := media.FindTools(t.Context())
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	tools.Encoder = "libx264"
	src := t.TempDir()
	video := filepath.Join(src, "[Sub] Test - 01.mkv")
	ass := filepath.Join(t.TempDir(), "in.ass")
	font := filepath.Join(t.TempDir(), "Fansub Font.ttf")
	os.WriteFile(ass, []byte(`[Script Info]
ScriptType: v4.00+

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Default,Fansub Font,48,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,2,0,2,10,10,30,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:01.00,0:00:04.00,Default,,0,0,0,,內嵌的字幕
`), 0o644)
	os.WriteFile(font, []byte("font bytes"), 0o644)
	out, err := exec.Command(tools.FFmpeg, "-v", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=320x180:rate=24:duration=12", "-f", "lavfi", "-i", "sine=duration=12",
		"-i", ass, "-map", "0:v", "-map", "1:a", "-map", "2:s",
		"-c:v", "libx264", "-preset", "ultrafast", "-g", "48", "-pix_fmt", "yuv420p", "-c:a", "flac", "-c:s", "ass",
		"-metadata:s:a:0", "language=jpn", "-attach", font, "-metadata:s:t", "mimetype=font/ttf", video).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	// Big5, as many fansub .srt files are.
	os.WriteFile(filepath.Join(src, "[Sub] Test - 01.tc.srt"),
		[]byte("1\r\n00:00:01,000 --> 00:00:02,000\r\n\xa5\x7e\xb1\xbe\xa6\x72\xb9\xf5\r\n"), 0o644) // 外掛字幕

	h := newHandler(t, tools)
	admin := setupAdmin(t, h)
	w := admin.do("POST", "/api/admin/anime/import", map[string]any{"subjectId": 1, "title": "測試", "source": src,
		"mode": "link", "items": []map[string]any{{"source": video, "number": 1,
			"subtitles": []string{filepath.Join(src, "[Sub] Test - 01.tc.srt")}}}})
	expect(t, w, http.StatusAccepted)
	started := decode[struct{ WorkID, JobID int64 }](t, w)
	waitJob(t, admin, started.JobID)

	w = admin.do("GET", fmt.Sprintf("/api/anime/works/%d", started.WorkID), nil)
	ep := decode[struct{ Episodes []struct{ ID int64 } }](t, w).Episodes[0].ID
	url := func(path string) string { return fmt.Sprintf("/api/anime/episodes/%d/%s", ep, path) }

	w = admin.do("GET", url("playback"), nil)
	expect(t, w, http.StatusOK)
	pb := decode[struct {
		Mode         string
		DefaultAudio int
		Audio        []struct {
			Index    int
			Language string
		}
		Subtitles []struct {
			ID, Script string
			Default    bool
		}
		Fonts []string
	}](t, w)
	if pb.Mode != "hls" || len(pb.Audio) != 1 || pb.Audio[0].Language != "ja" || pb.DefaultAudio != pb.Audio[0].Index {
		t.Fatalf("playback: %s", w.Body.String())
	}
	if len(pb.Subtitles) != 2 || pb.Subtitles[0].ID != "f0" || pb.Subtitles[0].Script != "traditional" ||
		!pb.Subtitles[0].Default || pb.Subtitles[1].Default || len(pb.Fonts) != 1 {
		t.Fatalf("subtitles and fonts: %s", w.Body.String())
	}

	w = admin.do("GET", url("hls/master.m3u8"), nil)
	expect(t, w, http.StatusOK)
	query := fmt.Sprintf("?audio=%d", pb.DefaultAudio)
	if !strings.Contains(w.Body.String(), "src/index.m3u8"+query) {
		t.Fatalf("master: %s", w.Body.String())
	}
	w = admin.do("GET", url("hls/src/index.m3u8"+query), nil)
	expect(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), "0.ts"+query) || !strings.HasSuffix(w.Body.String(), "#EXT-X-ENDLIST\n") {
		t.Fatalf("playlist: %s", w.Body.String())
	}
	w = admin.do("GET", url("hls/src/1.ts"+query), nil)
	expect(t, w, http.StatusOK)
	if w.Header().Get("Content-Type") != "video/mp2t" || w.Body.Len() < 1000 || w.Body.Bytes()[0] != 0x47 {
		t.Fatalf("segment: %s, %d bytes", w.Header().Get("Content-Type"), w.Body.Len())
	}
	expect(t, admin.do("GET", url("hls/720/index.m3u8"), nil), http.StatusNotFound) // smaller than 720p already
	expect(t, admin.do("GET", url("hls/src/99.ts"), nil), http.StatusNotFound)
	expect(t, admin.do("GET", url("hls/master.m3u8?audio=7"), nil), http.StatusNotFound)
	expect(t, admin.do("GET", url("hls/src/x.ts"), nil), http.StatusUnprocessableEntity)

	// Streamed, the file as it is goes only to whoever may save it.
	expect(t, admin.do("GET", url("video"), nil), http.StatusOK)
	shares := fmt.Sprintf("/api/admin/anime/works/%d/shares", started.WorkID)
	for _, download := range []bool{false, true} {
		w = admin.do("POST", shares, map[string]any{"expires": "7d", "canDownload": download})
		expect(t, w, http.StatusCreated)
		shared := fmt.Sprintf("/api/s/%s/anime/episodes/%d/", decode[struct{ Token string }](t, w).Token, ep)
		guest := &client{t: t, h: h, remote: public}
		expect(t, guest.do("GET", shared+"hls/master.m3u8", nil), http.StatusOK)
		want := http.StatusForbidden
		if download {
			want = http.StatusOK
		}
		expect(t, guest.do("GET", shared+"video", nil), want)
	}

	w = admin.do("GET", url("subtitles/f0"), nil)
	expect(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), "外掛字幕") || !strings.Contains(w.Body.String(), "[Events]") {
		t.Fatalf("srt as ass: %s", w.Body.String())
	}
	w = admin.do("GET", url("subtitles/"+pb.Subtitles[1].ID), nil)
	expect(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), "內嵌的字幕") {
		t.Fatalf("embedded subtitle: %s", w.Body.String())
	}
	expect(t, admin.do("GET", url("subtitles/s0"), nil), http.StatusNotFound) // the video stream
	w = admin.do("GET", "/api/anime/fonts/"+pb.Fonts[0], nil)
	expect(t, w, http.StatusOK)
	if w.Body.String() != "font bytes" || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("font: %q, %s", w.Body.String(), w.Header().Get("Cache-Control"))
	}
	expect(t, admin.do("GET", "/api/anime/fonts/..%2Fhako.db", nil), http.StatusNotFound)

	// The import queues the job that makes the thumbnail and storyboard.
	deadline := time.Now().Add(time.Minute)
	for admin.do("GET", url("thumbnail"), nil).Code != http.StatusOK {
		if time.Now().After(deadline) {
			t.Fatal("no thumbnail")
		}
		time.Sleep(50 * time.Millisecond)
	}
	w = admin.do("GET", url("storyboard/storyboard.vtt"), nil)
	expect(t, w, http.StatusOK)
	// Sheets are named relative to the cue file, which share links serve too.
	if !strings.Contains(w.Body.String(), "\n0.jpg#xywh=") {
		t.Fatalf("storyboard: %s", w.Body.String())
	}
	expect(t, admin.do("GET", url("storyboard/0.jpg"), nil), http.StatusOK)
	expect(t, admin.do("GET", url("storyboard/..%2F..%2Fx"), nil), http.StatusNotFound)
	w = admin.do("GET", fmt.Sprintf("/api/anime/works/%d", started.WorkID), nil)
	if !strings.Contains(w.Body.String(), `"thumbnail":true`) {
		t.Fatalf("work: %s", w.Body.String())
	}
	w = admin.do("GET", url("playback"), nil)
	if !strings.Contains(w.Body.String(), `"storyboard":true`) {
		t.Fatalf("playback after analysis: %s", w.Body.String())
	}
}

func waitJob(t *testing.T, c *client, id int64) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		w := c.do("GET", fmt.Sprintf("/api/admin/jobs/%d", id), nil)
		expect(t, w, http.StatusOK)
		if status := decode[struct{ Status string }](t, w).Status; status == "done" {
			return
		} else if status == "failed" || time.Now().After(deadline) {
			t.Fatalf("job: %s", w.Body.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}
