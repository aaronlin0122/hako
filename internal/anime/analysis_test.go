package anime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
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
	if j := f.runJobs(t, jobID+1); j.Kind != analyzeJobKind || j.Status != jobs.Failed || j.Subject == "" {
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
	// The admin's list of openings says why there is none.
	var workID int64
	if err := f.db.QueryRow(`SELECT id FROM works`).Scan(&workID); err != nil {
		t.Fatal(err)
	}
	if songs, err := f.svc.WorkSongs(ctx, workID); err != nil || len(songs) != 1 ||
		songs[0].OpeningFrom != SongUnreadable {
		t.Fatalf("songs of a broken file: %+v %v", songs, err)
	}
	_, _ = f.db.Exec(`UPDATE analysis_failures SET failed_at = 0`)
	analyze()
	if failedAt() != 0 {
		t.Fatal("an unchanged broken file was read again")
	}
	// Retrying the failed job reads it again, unchanged or not.
	j := analyze()
	_, _ = f.db.Exec(`UPDATE analysis_failures SET failed_at = 0`)
	if err := f.runner.Retry(ctx, j.ID); err != nil {
		t.Fatal(err)
	}
	f.runJobs(t, j.ID)
	if failedAt() == 0 {
		t.Fatal("a retried job skipped the file that failed before")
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

// TestLibraryAnalysisKeepsOneRun checks that the analysis queued at each
// start replaces the finished one before it, so the task list does not
// grow by a line per start.
func TestLibraryAnalysisKeepsOneRun(t *testing.T) {
	tools, err := media.FindTools(t.Context())
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	f := newFixture(t)
	f.svc.UseTools(tools, nil)
	ctx := context.Background()
	for range 3 {
		if err := f.svc.EnqueueAnalysis(ctx, 0); err != nil {
			t.Fatal(err)
		}
		var id int64
		if err := f.db.QueryRow(`SELECT MAX(id) FROM jobs WHERE kind = ?`, analyzeJobKind).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if j := f.runJobs(t, id); j.Status != jobs.Done {
			t.Fatalf("analysis: %+v", j)
		}
	}
	var runs int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM jobs WHERE kind = ?`, analyzeJobKind).Scan(&runs); err != nil {
		t.Fatal(err)
	}
	if runs != 1 {
		t.Fatalf("%d analysis runs kept, want 1", runs)
	}
}

// TestWorkAnalysisQueuedOnce checks that asking again for a work's analysis
// while one waits, for it or for the whole library, queues nothing more.
func TestWorkAnalysisQueuedOnce(t *testing.T) {
	tools, err := media.FindTools(t.Context())
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	f := newFixture(t)
	f.svc.UseTools(tools, nil)
	ctx := context.Background()
	if _, err := f.db.Exec(`INSERT INTO works (id, title, folder, created_at, updated_at) VALUES (7, 'W', 'W', 0, 0),
		(8, 'X', 'X', 0, 0)`); err != nil {
		t.Fatal(err)
	}
	count := func() (n int) {
		t.Helper()
		if err := f.db.QueryRow(`SELECT COUNT(*) FROM jobs WHERE kind = ? AND status = ?`, analyzeJobKind, jobs.Queued).
			Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, work := range []int64{7, 7, 8} {
		if err := f.svc.EnqueueAnalysis(ctx, work); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(); n != 2 {
		t.Fatalf("%d queued, want one per work", n)
	}
	if _, err := f.db.Exec(`DELETE FROM jobs`); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.EnqueueAnalysis(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.EnqueueAnalysis(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 1 {
		t.Fatalf("%d queued, want the library's alone", n)
	}
}

func TestAnalysisRemembersFilesWithoutVideo(t *testing.T) {
	tools, err := media.FindTools(t.Context())
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not on PATH")
	}
	f := newFixture(t)
	f.svc.UseTools(tools, nil)
	ctx := context.Background()
	if err := os.MkdirAll(f.src, 0o755); err != nil {
		t.Fatal(err)
	}
	// ffmpeg reads it without complaint, but there is no picture in it.
	audio := filepath.Join(f.src, "a - 01.mp4")
	if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "sine=duration=2", audio).CombinedOutput(); err != nil {
		t.Fatalf("make audio-only file: %v %s", err, out)
	}
	_, jobID, err := f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeLink,
		Items: []ImportItem{{Source: audio, Number: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	f.runJobs(t, jobID)
	f.runJobs(t, jobID+1)
	var failures int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM analysis_failures`).Scan(&failures); err != nil || failures != 1 {
		t.Fatalf("failures recorded: %d %v, want 1", failures, err)
	}
	var workID int64
	if err := f.db.QueryRow(`SELECT id FROM works`).Scan(&workID); err != nil {
		t.Fatal(err)
	}
	songs, err := f.svc.WorkSongs(ctx, workID)
	if err != nil || len(songs) != 1 || songs[0].OpeningFrom != SongUnreadable {
		t.Fatalf("songs: %+v %v", songs, err)
	}

	// A run queued for one work does not stand in for the whole library's.
	if err := f.svc.EnqueueAnalysis(ctx, workID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.EnqueueAnalysis(ctx, 0); err != nil {
		t.Fatal(err)
	}
	var library int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM jobs WHERE kind = ? AND status = ?
		AND coalesce(json_extract(payload, '$.workId'), 0) = 0`, analyzeJobKind, jobs.Queued).Scan(&library); err != nil || library != 1 {
		t.Fatalf("library runs queued: %d %v, want 1", library, err)
	}
}

// A whole-library run hako kept crashing on is not replaced at the next
// start: a new one would only crash it again.
func TestCrashedAnalysisIsNotRunAgainAtStart(t *testing.T) {
	tools, err := media.FindTools(t.Context())
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	f := newFixture(t)
	f.svc.UseTools(tools, nil)
	ctx := context.Background()
	if _, err := f.db.Exec(`INSERT INTO jobs (kind, subject, payload, status, error, created_at)
		VALUES (?, '', '{}', ?, ?, 0)`, analyzeJobKind, jobs.Failed, apperr.Encode(jobs.ErrCrashed)); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.EnqueueAnalysis(ctx, 0); err != nil {
		t.Fatal(err)
	}
	var failed, queued int
	if err := f.db.QueryRow(`SELECT COUNT(*) FILTER (WHERE status = ?), COUNT(*) FILTER (WHERE status = ?)
		FROM jobs WHERE kind = ?`, jobs.Failed, jobs.Queued, analyzeJobKind).Scan(&failed, &queued); err != nil {
		t.Fatal(err)
	}
	if failed != 1 || queued != 0 {
		t.Fatalf("failed %d, queued %d; want the crashed run kept and none queued", failed, queued)
	}
}
