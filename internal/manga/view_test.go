package manga

import (
	"context"
	"os"
	"testing"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/jobs"
)

// Pages hako kept crashing on making are failed at start, not queued
// again; one left pending by a lost job is queued.
func TestRecheckLeavesCrashedViews(t *testing.T) {
	s := progressDB(t)
	s.viewDir = t.TempDir()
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
	s.viewDir = t.TempDir()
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
	s.viewDir = t.TempDir()
	s.jobs = jobs.New(s.db)
	s.jobs.Handle(viewJobKind, func(context.Context, *jobs.Job, jobs.Progress) error { return nil })
	addSeries(t, s.db, 1, 2, 10)
	if err := os.MkdirAll(s.viewPath(101), 0o755); err != nil {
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
