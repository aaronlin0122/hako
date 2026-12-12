package anime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/media"
	"github.com/aaronlin0122/hako/internal/place"
)

// TestAnalysisSkipsBrokenFiles checks that a file analysis could not read
// is not read again until it changes, and that a run over the whole
// library replaces the failed runs before it.
func TestAnalysisSkipsBrokenFiles(t *testing.T) {
	tools, err := media.FindTools(t.Context())
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	f := newFixture(t)
	f.svc.UseTools(tools, nil)
	ctx := context.Background()
	video := filepath.Join(f.src, "a - 01.mkv")
	writeFile(t, video, "not a video")
	_, jobID, err := f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeLink,
		Items: []ImportItem{{Source: video, Number: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if j := f.runJobs(t, jobID); j.Status != jobs.Done {
		t.Fatalf("import: %+v", j)
	}
	// The import queued an analysis of its own work; let it fail first.
	if j := f.runJobs(t, jobID+1); j.Kind != analyzeJobKind || j.Status != jobs.Failed {
		t.Fatalf("work analysis: %+v", j)
	}

	analyze := func() *jobs.Job {
		t.Helper()
		if err := f.svc.EnqueueAnalysis(ctx, 0); err != nil {
			t.Fatal(err)
		}
		var id int64
		if err := f.db.QueryRow(`SELECT MAX(id) FROM jobs WHERE kind = ?`, analyzeJobKind).Scan(&id); err != nil {
			t.Fatal(err)
		}
		j := f.runJobs(t, id)
		// The one file that failed is named, so the admin knows which to fix.
		if j.Status != jobs.Failed || !errors.Is(j.Error, ErrAnalysisFailedOne) ||
			fmt.Sprint(j.Error.Params["episode"]) != "1" || fmt.Sprint(j.Error.Params["title"]) == "" {
			t.Fatalf("analysis: %+v", j)
		}
		var failedJobs int
		_ = f.db.QueryRow(`SELECT COUNT(*) FROM jobs WHERE kind = ? AND status = ?`, analyzeJobKind, jobs.Failed).Scan(&failedJobs)
		if failedJobs != 1 {
			t.Fatalf("%d failed analysis jobs, want 1", failedJobs)
		}
		return j
	}
	failedAt := func() int64 {
		t.Helper()
		var at int64
		if err := f.db.QueryRow(`SELECT failed_at FROM analysis_failures`).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}

	analyze()
	if failedAt() == 0 {
		t.Fatal("failure not recorded")
	}
	_, _ = f.db.Exec(`UPDATE analysis_failures SET failed_at = 0`)
	analyze()
	if failedAt() != 0 {
		t.Fatal("an unchanged broken file was read again")
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(video, later, later); err != nil {
		t.Fatal(err)
	}
	analyze()
	if failedAt() == 0 {
		t.Fatal("a changed file was not read again")
	}

	// The player is told the file cannot be read, not that the server failed.
	var episode int64
	if err := f.db.QueryRow(`SELECT id FROM episodes`).Scan(&episode); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Playback(ctx, episode); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("playback of a broken file: %v", err)
	}
}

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
		{"named", 0, []media.Chapter{ch(0, 95, "Prologue"), ch(95, 185, "Opening"), ch(185, 1400, "Part A")}, &Span{95, 185}},
		{"op number", 0, []media.Chapter{ch(0, 90, "OP1"), ch(90, 1400, "A")}, &Span{0, 90}},
		{"japanese", 0, []media.Chapter{ch(10, 100, "オープニング")}, &Span{10, 100}},
		{"file clock", 1.5, []media.Chapter{ch(11.5, 101.5, "Intro")}, &Span{10, 100}},
		{"too short is a mark", 0, []media.Chapter{ch(0, 5, "OP"), ch(60, 150, "Opening Theme")}, &Span{60, 150}},
		{"unnamed", 0, []media.Chapter{ch(0, 90, "Chapter 01"), ch(90, 180, "Chapter 02")}, nil},
		{"operation is not op", 0, []media.Chapter{ch(0, 90, "Operation")}, nil},
		{"none", 0, nil, nil},
	}
	ending := songOf(&media.Info{Chapters: []media.Chapter{ch(0, 90, "OP"), ch(90, 1290, "Part A"),
		ch(1290, 1380, "ED"), ch(1380, 1440, "Preview")}}, endingTitle)
	if ending == nil || *ending != (Span{1290, 1380}) {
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

// TestFontsAreStoredOnce checks that a font two episodes both carry is
// stored, and named, once, and that the episodes' own caches keep no copy.
func TestFontsAreStoredOnce(t *testing.T) {
	tools, err := media.FindTools(t.Context())
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	f := newFixture(t)
	f.svc.UseTools(tools, nil)
	ctx := context.Background()
	if err := os.MkdirAll(f.src, 0o755); err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(t.TempDir(), "Shared.TTF")
	own := filepath.Join(t.TempDir(), "own.otf")
	writeFile(t, shared, "the font both carry")
	writeFile(t, own, "the second episode's own font")
	var items []ImportItem
	for n, fonts := range [][]string{{shared}, {shared, own}} {
		video := filepath.Join(f.src, fmt.Sprintf("a - %02d.mkv", n+1))
		args := []string{"-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=160x90:duration=2",
			"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p"}
		for _, font := range fonts {
			args = append(args, "-attach", font)
		}
		args = append(args, "-metadata:s:t", "mimetype=font/ttf", video)
		if out, err := exec.Command(tools.FFmpeg, args...).CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg: %v %s", err, out)
		}
		items = append(items, ImportItem{Source: video, Number: float64(n + 1)})
	}
	_, jobID, err := f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeLink, Items: items})
	if err != nil {
		t.Fatal(err)
	}
	if j := f.runJobs(t, jobID); j.Status != jobs.Done {
		t.Fatalf("import: %+v", j)
	}
	rows, err := f.db.Query(`SELECT id FROM episodes WHERE path IS NOT NULL ORDER BY number`)
	if err != nil {
		t.Fatal(err)
	}
	var episodes []int64
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		episodes = append(episodes, id)
	}
	rows.Close()

	var fonts [][]string
	for _, id := range episodes {
		p, err := f.svc.Playback(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		fonts = append(fonts, p.Fonts)
		if _, err := os.Stat(filepath.Join(f.svc.cacheDir(id), "fonts")); !os.IsNotExist(err) {
			t.Errorf("episode %d keeps its own fonts: %v", id, err)
		}
	}
	if len(fonts) != 2 || len(fonts[0]) != 1 || len(fonts[1]) != 2 || fonts[1][0] != fonts[0][0] {
		t.Fatalf("fonts = %q", fonts)
	}
	if filepath.Ext(fonts[0][0]) != ".ttf" || filepath.Ext(fonts[1][1]) != ".otf" {
		t.Errorf("extensions: %q", fonts)
	}
	path, err := f.svc.FontFile(fonts[1][1])
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "the second episode's own font" {
		t.Errorf("stored font = %q", b)
	}
	stored, _ := os.ReadDir(filepath.Join(f.svc.mediaDir, fontsDir))
	if len(stored) != 2 {
		t.Errorf("%d fonts stored, want 2", len(stored))
	}
	// A cleared shared folder is filled again on the next play.
	if err := os.RemoveAll(filepath.Join(f.svc.mediaDir, fontsDir)); err != nil {
		t.Fatal(err)
	}
	if p, err := f.svc.Playback(ctx, episodes[1]); err != nil || len(p.Fonts) != 2 {
		t.Fatalf("after clearing: %v %v", p, err)
	}
	if _, err := f.svc.FontFile(fonts[1][1]); err != nil {
		t.Errorf("not stored again: %v", err)
	}
	for _, name := range []string{"../fonts.json", "Shared.TTF", strings.Repeat("0", 64)} {
		if _, err := f.svc.FontFile(name); !errors.Is(err, ErrNoSuchTrack) {
			t.Errorf("FontFile(%q) = %v", name, err)
		}
	}
}

// TestPruneFonts checks that only fonts no episode lists, stored over a day
// ago, are removed.
func TestPruneFonts(t *testing.T) {
	f := newFixture(t)
	if err := f.svc.PruneFonts(time.Now()); err != nil {
		t.Fatalf("no store yet: %v", err)
	}
	store := filepath.Join(f.svc.mediaDir, fontsDir)
	name := func(c string) string { return strings.Repeat(c, 64) + ".ttf" }
	listed, orphan, fresh := name("a"), name("b"), name("c")
	for _, n := range []string{listed, orphan, fresh, "notes.txt"} {
		writeFile(t, filepath.Join(store, n), n)
	}
	old := time.Now().Add(-48 * time.Hour)
	for _, n := range []string{listed, orphan, "notes.txt"} {
		if err := os.Chtimes(filepath.Join(store, n), old, old); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(f.svc.cacheDir(7), fontIndex), `["`+listed+`"]`)
	writeFile(t, filepath.Join(f.svc.cacheDir(8), fontIndex), `not json`)
	if err := f.svc.PruneFonts(time.Now()); err != nil {
		t.Fatal(err)
	}
	for n, want := range map[string]bool{listed: true, orphan: false, fresh: true, "notes.txt": true} {
		_, err := os.Stat(filepath.Join(store, n))
		if (err == nil) != want {
			t.Errorf("%s kept = %v, want %v", n, err == nil, want)
		}
	}
}
