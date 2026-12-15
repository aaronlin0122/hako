package manga

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
)

// withLibrary gives s a library, where volumes' views are kept.
func withLibrary(t *testing.T, s *Service) {
	t.Helper()
	s.lib = library.NewService(s.db)
	if _, err := s.lib.SetRoot(t.Context(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
}

func viewPath(t *testing.T, s *Service, id int64) string {
	t.Helper()
	p, err := s.viewPath(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func writePage(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Views made before they lived in the library move there; until then they
// are read where they are.
func TestMovePages(t *testing.T) {
	s := progressDB(t)
	withLibrary(t, s)
	s.oldViewDir = filepath.Join(t.TempDir(), "manga-pages")
	addSeries(t, s.db, 1, 2, 1)
	writePage(t, filepath.Join(s.oldViewDir, "101", "1.jpg"), "old 101")
	writePage(t, filepath.Join(s.oldViewDir, "102", "1.jpg"), "old 102")
	writePage(t, viewPath(t, s, 102)+"/1.jpg", "new 102") // made again since
	writePage(t, filepath.Join(s.oldViewDir, "999", "1.jpg"), "removed volume")
	writePage(t, filepath.Join(s.oldViewDir, "101.new", "1.jpg"), "cut short")

	if p, err := s.PageFile(t.Context(), 101, 0); err != nil || p != filepath.Join(s.oldViewDir, "101", "1.jpg") {
		t.Fatalf("before the move: %q, %v", p, err)
	}
	if err := s.MovePages(t.Context()); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int64]string{101: "old 101", 102: "new 102"} {
		p, err := s.PageFile(t.Context(), id, 0)
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(p); string(b) != want || p != filepath.Join(viewPath(t, s, id), "1.jpg") {
			t.Errorf("volume %d: %q in %s, want %q", id, b, p, want)
		}
	}
	if _, err := os.Stat(viewPath(t, s, 999)); err == nil {
		t.Error("a removed volume's pages moved")
	}
	if _, err := os.Stat(s.oldViewDir); err == nil {
		t.Error("the old folder is left")
	}
}

// A view on another drive is copied whole.
func TestCopyTree(t *testing.T) {
	from, to := t.TempDir(), filepath.Join(t.TempDir(), "to")
	writePage(t, filepath.Join(from, "1.jpg"), "one")
	writePage(t, filepath.Join(from, "sub", "2.jpg"), "two")
	if err := copyTree(from, to); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"1.jpg": "one", "sub/2.jpg": "two"} {
		if b, err := os.ReadFile(filepath.Join(to, name)); err != nil || string(b) != want {
			t.Errorf("%s: %q, %v", name, b, err)
		}
	}
}

// Pages hako kept crashing on making are failed at start, not queued
// again; one left pending by a lost job is queued.
func TestRecheckLeavesCrashedViews(t *testing.T) {
	s := progressDB(t)
	withLibrary(t, s)
	s.jobs = jobs.New(s.db)
	s.jobs.Handle(viewJobKind, func(context.Context, *jobs.Job, jobs.Progress) error { return nil })
	s.jobs.OnRetry(viewJobKind, s.retryView)
	addSeries(t, s.db, 1, 2, 10)
	if _, err := s.db.Exec(`UPDATE manga_volumes SET view = 'pending'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO jobs (kind, subject, payload, status, error, created_at)
		VALUES (?, '', '{"volumeId":101}', ?, ?, 0)`, viewJobKind, jobs.Failed, apperr.Encode(jobs.ErrCrashed)); err != nil {
		t.Fatal(err)
	}
	if err := s.Recheck(t.Context()); err != nil {
		t.Fatal(err)
	}
	rows, err := s.db.Query(`SELECT json_extract(payload, '$.volumeId') FROM jobs WHERE status = ?`, jobs.Queued)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var queued []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		queued = append(queued, id)
	}
	if len(queued) != 1 || queued[0] != 102 {
		t.Fatalf("queued %v, want only volume 102", queued)
	}
	var view, why string
	if err := s.db.QueryRow(`SELECT view, view_error FROM manga_volumes WHERE id = 101`).Scan(&view, &why); err != nil {
		t.Fatal(err)
	}
	if view != "failed" || why != jobs.ErrCrashed.Code {
		t.Fatalf("crashed volume: %s %q", view, why)
	}

	// Retried, it is being made again.
	var jobID int64
	if err := s.db.QueryRow(`SELECT id FROM jobs WHERE status = ?`, jobs.Failed).Scan(&jobID); err != nil {
		t.Fatal(err)
	}
	if err := s.jobs.Retry(t.Context(), jobID); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(`SELECT view FROM manga_volumes WHERE id = 101`).Scan(&view); err != nil || view != "pending" {
		t.Fatalf("retried volume: %s %v", view, err)
	}
}

// A volume queued again by 重新製作 after a crash is not failed by the
// crashed job still listed.
func TestRecheckKeepsRebuiltVolume(t *testing.T) {
	s := progressDB(t)
	withLibrary(t, s)
	s.jobs = jobs.New(s.db)
	s.jobs.Handle(viewJobKind, func(context.Context, *jobs.Job, jobs.Progress) error { return nil })
	addSeries(t, s.db, 1, 1, 10)
	if _, err := s.db.Exec(`INSERT INTO jobs (kind, subject, payload, status, error, created_at)
		VALUES (?, '', '{"volumeId":101}', ?, ?, 0)`, viewJobKind, jobs.Failed, apperr.Encode(jobs.ErrCrashed)); err != nil {
		t.Fatal(err)
	}
	if err := s.Rebuild(t.Context(), 101); err != nil {
		t.Fatal(err)
	}
	if err := s.Recheck(t.Context()); err != nil {
		t.Fatal(err)
	}
	var view string
	if err := s.db.QueryRow(`SELECT view FROM manga_volumes WHERE id = 101`).Scan(&view); err != nil || view != "pending" {
		t.Fatalf("rebuilt volume: %s %v", view, err)
	}
}

func TestViewOfRemovedVolumeIsDone(t *testing.T) {
	s := progressDB(t)
	if err := s.runView(context.Background(), &jobs.Job{Payload: []byte(`{"volumeId":999}`)}, func(int, int) {}); err != nil {
		t.Fatalf("view of a removed volume: %v", err)
	}
}

// At start a ready volume whose view folder is gone is made again; one
// whose folder is there is left alone.
func TestRecheckRemakesMissingViews(t *testing.T) {
	s := progressDB(t)
	withLibrary(t, s)
	s.jobs = jobs.New(s.db)
	s.jobs.Handle(viewJobKind, func(context.Context, *jobs.Job, jobs.Progress) error { return nil })
	addSeries(t, s.db, 1, 2, 10)
	if err := os.MkdirAll(viewPath(t, s, 101), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.Recheck(t.Context()); err != nil {
		t.Fatal(err)
	}
	var queued []int64
	rows, err := s.db.Query(`SELECT json_extract(payload, '$.volumeId') FROM jobs WHERE status = ?`, jobs.Queued)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		queued = append(queued, id)
	}
	if len(queued) != 1 || queued[0] != 102 {
		t.Fatalf("queued %v, want only volume 102", queued)
	}
}
