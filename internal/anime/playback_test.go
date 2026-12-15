package anime

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/media"
	"github.com/aaronlin0122/hako/internal/place"
)

func TestSongOf(t *testing.T) {
	ch := func(start, end float64, title string) media.Chapter {
		return media.Chapter{Start: start, End: end, Title: title}
	}
	cases := []struct {
		name     string
		start    float64
		chapters []media.Chapter
		want     *Span
	}{
		{"named", 0, []media.Chapter{ch(0, 95, "Prologue"), ch(95, 185, "Opening"), ch(185, 1400, "Part A")}, &Span{95, 185, true}},
		{"op number", 0, []media.Chapter{ch(0, 90, "OP1"), ch(90, 1400, "A")}, &Span{0, 90, true}},
		{"japanese", 0, []media.Chapter{ch(10, 100, "オープニング")}, &Span{10, 100, true}},
		{"file clock", 1.5, []media.Chapter{ch(11.5, 101.5, "OP")}, &Span{10, 100, true}},
		{"intro is not skipped unasked", 0, []media.Chapter{ch(0, 90, "Intro"), ch(90, 1400, "Part A")}, &Span{0, 90, false}},
		{"too short is a mark", 0, []media.Chapter{ch(0, 5, "OP"), ch(60, 150, "Opening Theme")}, &Span{60, 150, true}},
		{"unnamed", 0, []media.Chapter{ch(0, 90, "Chapter 01"), ch(90, 180, "Chapter 02")}, nil},
		{"operation is not op", 0, []media.Chapter{ch(0, 90, "Operation")}, nil},
		{"intro is a cold open before the opening", 0, []media.Chapter{ch(0, 60, "Intro"), ch(60, 150, "Opening"),
			ch(150, 1400, "Part A")}, &Span{60, 150, true}},
		{"opening end is after it", 0, []media.Chapter{ch(0, 30, "Avant"), ch(30, 120, "Opening End"),
			ch(120, 1400, "Part A")}, nil},
		{"none", 0, nil, nil},
	}
	ending := songOf(&media.Info{Chapters: []media.Chapter{ch(0, 90, "OP"), ch(90, 1290, "Part A"),
		ch(1290, 1380, "ED"), ch(1380, 1440, "Preview")}}, endingTitle)
	if ending == nil || *ending != (Span{1290, 1380, true}) {
		t.Errorf("ending = %v", ending)
	}
	for _, c := range cases {
		got := songOf(&media.Info{StartTime: c.start, Chapters: c.chapters}, openingTitle)
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: opening = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestOpeningFromChapters checks that the player is told where the opening
// is, also for an episode analysed before chapters were read, whose stream
// cache must survive reading them.
func TestOpeningFromChapters(t *testing.T) {
	tools, err := media.FindTools(t.Context())
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	f := newFixture(t)
	f.svc.UseTools(tools, nil)
	ctx := context.Background()
	chapters := filepath.Join(t.TempDir(), "chapters.txt")
	writeFile(t, chapters, ";FFMETADATA1\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=0\nEND=3000\ntitle=Avant\n"+
		"[CHAPTER]\nTIMEBASE=1/1000\nSTART=3000\nEND=27000\ntitle=Opening\n")
	video := filepath.Join(f.src, "a - 01.mkv")
	if err := os.MkdirAll(f.src, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(tools.FFmpeg, "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=160x90:duration=30",
		"-i", chapters, "-map", "0:v", "-map_chapters", "1", "-c:v", "libx264", "-preset", "ultrafast",
		"-pix_fmt", "yuv420p", video).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	_, jobID, err := f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeLink,
		Items: []ImportItem{{Source: video, Number: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if j := f.runJobs(t, jobID); j.Status != jobs.Done {
		t.Fatalf("import: %+v", j)
	}
	var episode int64
	if err := f.db.QueryRow(`SELECT id FROM episodes`).Scan(&episode); err != nil {
		t.Fatal(err)
	}
	opening := func() *Span {
		t.Helper()
		p, err := f.svc.Playback(ctx, episode)
		if err != nil {
			t.Fatal(err)
		}
		return p.Opening
	}
	if o := opening(); o == nil || o.Start != 3 || o.End != 27 {
		t.Fatalf("opening = %+v, want 3 to 27", o)
	}

	// The work page shows the probed file, not the listed length or the
	// size taken at import.
	if _, err := f.db.Exec(`UPDATE episodes SET size_bytes = 0, duration_seconds = 1440`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Playback(ctx, episode); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(video)
	if err != nil {
		t.Fatal(err)
	}
	var workID int64
	_ = f.db.QueryRow(`SELECT work_id FROM episodes`).Scan(&workID)
	w, err := f.svc.Work(ctx, workID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if e := w.Episodes[0]; e.DurationSeconds != 30 || e.Width != 160 || e.Height != 90 || e.SizeBytes != 0 {
		t.Fatalf("episode before a new probe = %+v", e)
	}
	_, _ = f.db.Exec(`UPDATE episode_media SET file_size = 0`)
	if _, err := f.svc.Playback(ctx, episode); err != nil {
		t.Fatal(err)
	}
	if w, err = f.svc.Work(ctx, workID, 0); err != nil {
		t.Fatal(err)
	}
	if e := w.Episodes[0]; e.SizeBytes != fi.Size() {
		t.Fatalf("size after a new probe = %d, want %d", e.SizeBytes, fi.Size())
	}

	// As stored before chapters were read.
	if _, err := f.db.Exec(`UPDATE episode_media SET info = json_remove(info, '$.chapters')`); err != nil {
		t.Fatal(err)
	}
	cached := filepath.Join(f.svc.cacheDir(episode), "kept")
	writeFile(t, cached, "segment")
	if o := opening(); o == nil || o.Start != 3 {
		t.Fatalf("opening after an old analysis = %+v", o)
	}
	if _, err := os.Stat(cached); err != nil {
		t.Errorf("reading chapters threw away the stream cache: %v", err)
	}
	var stored int
	if err := f.db.QueryRow(`SELECT json_array_length(info, '$.chapters') FROM episode_media`).Scan(&stored); err != nil || stored != 2 {
		t.Errorf("stored chapters = %d, %v", stored, err)
	}
}

// Without ffmpeg, only these play, and only these go to a viewer who may
// not download.
func TestBrowserPlays(t *testing.T) {
	for path, want := range map[string]bool{
		`D:\動漫\a.MP4`: true, "a.m4v": true, "a.webm": true,
		"a.mkv": false, "a.avi": false, "a.ts": false, "a": false,
	} {
		if BrowserPlays(path) != want {
			t.Errorf("BrowserPlays(%q) = %v", path, !want)
		}
	}
}
