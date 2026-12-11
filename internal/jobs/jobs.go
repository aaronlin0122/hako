// Package jobs is hako's background job queue. Jobs are stored in SQLite and
// run one at a time; a job that was running when hako stopped is run again on
// the next start, so handlers must be safe to repeat.
package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
)

// Status values of a job.
const (
	Queued  = "queued"
	Running = "running"
	Done    = "done"
	Failed  = "failed"
)

// ErrNotFound is returned for an unknown job id.
var ErrNotFound = apperr.New(apperr.NotFound, "job_not_found")

// Job is one unit of background work.
type Job struct {
	ID         int64
	Kind       string
	Title      string
	Payload    json.RawMessage
	Status     string
	DoneUnits  int
	TotalUnits int
	Error      *apperr.Error // why a failed job failed
	CreatedAt  time.Time
	StartedAt  *time.Time
	FinishedAt *time.Time
}

// Progress reports how far a job has got, in units the handler chooses
// (files, bytes, …).
type Progress func(done, total int)

// Handler runs one job. Returning an error marks the job failed; the admin
// sees its code, or a fault for an error without one.
type Handler func(ctx context.Context, job *Job, progress Progress) error

// Runner stores and runs jobs.
type Runner struct {
	db       *sql.DB
	handlers map[string]Handler
	wake     chan struct{}
}

// New returns a Runner using db. Register handlers before calling Run.
func New(db *sql.DB) *Runner {
	return &Runner{db: db, handlers: map[string]Handler{}, wake: make(chan struct{}, 1)}
}

// Handle registers the handler for a kind of job.
func (r *Runner) Handle(kind string, h Handler) { r.handlers[kind] = h }

// Enqueue stores a job; Run picks it up.
func (r *Runner) Enqueue(ctx context.Context, kind, title string, payload any) (int64, error) {
	if _, ok := r.handlers[kind]; !ok {
		return 0, fmt.Errorf("no handler for job kind %q", kind)
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO jobs (kind, title, payload, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		kind, title, string(data), Queued, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	select {
	case r.wake <- struct{}{}:
	default:
	}
	return res.LastInsertId()
}

// Run works through queued jobs until ctx is cancelled.
func (r *Runner) Run(ctx context.Context) error {
	if _, err := r.db.ExecContext(ctx, `UPDATE jobs SET status = ? WHERE status = ?`, Queued, Running); err != nil {
		return err
	}
	for {
		job, err := r.next(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			slog.Error("jobs: pick next", "err", err)
		}
		if job == nil {
			select {
			case <-ctx.Done():
				return nil
			case <-r.wake:
			case <-time.After(time.Minute):
			}
			continue
		}
		r.run(ctx, job)
	}
}

func (r *Runner) next(ctx context.Context) (*Job, error) {
	row := r.db.QueryRowContext(ctx, selectJob+` WHERE status = ? ORDER BY id LIMIT 1`, Queued)
	job, err := scanJob(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	now := time.Now()
	_, err = r.db.ExecContext(ctx, `UPDATE jobs SET status = ?, started_at = ?, error = '' WHERE id = ?`,
		Running, now.Unix(), job.ID)
	job.Status, job.StartedAt = Running, &now
	return job, err
}

func (r *Runner) run(ctx context.Context, job *Job) {
	progress := func(done, total int) {
		job.DoneUnits, job.TotalUnits = done, total
		if _, err := r.db.ExecContext(ctx, `UPDATE jobs SET done_units = ?, total_units = ? WHERE id = ?`,
			done, total, job.ID); err != nil && ctx.Err() == nil {
			slog.Error("jobs: progress", "job", job.ID, "err", err)
		}
	}
	err := r.call(ctx, job, progress)
	if ctx.Err() != nil {
		return // stopping: leave it running so the next start picks it up again
	}
	status, msg := Done, ""
	if err != nil {
		status, msg = Failed, apperr.Encode(err)
		slog.Error("job failed", "job", job.ID, "kind", job.Kind, "err", err)
	}
	if _, err := r.db.ExecContext(context.WithoutCancel(ctx),
		`UPDATE jobs SET status = ?, error = ?, finished_at = ? WHERE id = ?`,
		status, msg, time.Now().Unix(), job.ID); err != nil {
		slog.Error("jobs: finish", "job", job.ID, "err", err)
	}
}

func (r *Runner) call(ctx context.Context, job *Job, progress Progress) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	h, ok := r.handlers[job.Kind]
	if !ok {
		return fmt.Errorf("unknown job kind %q", job.Kind)
	}
	return h(ctx, job, progress)
}

// Get returns one job.
func (r *Runner) Get(ctx context.Context, id int64) (*Job, error) {
	job, err := scanJob(r.db.QueryRowContext(ctx, selectJob+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return job, err
}

const selectJob = `SELECT id, kind, title, payload, status, done_units, total_units, error,
	created_at, started_at, finished_at FROM jobs`

type scanner interface{ Scan(dest ...any) error }

func scanJob(s scanner) (*Job, error) {
	var (
		j                 Job
		payload, failure  string
		created           int64
		started, finished sql.NullInt64
	)
	if err := s.Scan(&j.ID, &j.Kind, &j.Title, &payload, &j.Status, &j.DoneUnits, &j.TotalUnits, &failure,
		&created, &started, &finished); err != nil {
		return nil, err
	}
	j.Payload = json.RawMessage(payload)
	if failure != "" {
		j.Error = apperr.Decode(failure)
	}
	j.CreatedAt = time.Unix(created, 0)
	j.StartedAt = unixPtr(started)
	j.FinishedAt = unixPtr(finished)
	return &j, nil
}

func unixPtr(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := time.Unix(v.Int64, 0)
	return &t
}
