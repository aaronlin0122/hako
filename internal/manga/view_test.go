package manga

import (
	"context"
	"testing"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/jobs"
)

// Pages hako kept crashing on making are not queued again at start; one
// left pending by a lost job is.
func TestRecheckLeavesCrashedViews(t *testing.T) {
	s := progressDB(t)
	s.viewDir = t.TempDir()
	s.jobs = jobs.New(s.db)
	s.jobs.Handle(viewJobKind, func(context.Context, *jobs.Job, jobs.Progress) error { return nil })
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
}
