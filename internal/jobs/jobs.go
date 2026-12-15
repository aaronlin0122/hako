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

// Errors a person can act on.
var (
	ErrNotFound  = apperr.New(apperr.NotFound, "job_not_found")
	ErrNotFailed = apperr.New(apperr.Conflict, "job_not_failed")
	// ErrCrashed fails a job hako stopped without warning in maxCrashes
	// times: it may be what brought hako down.
	ErrCrashed = apperr.New(apperr.Internal, "job_crashed")
)

// maxCrashes is how many times hako may stop without warning while a job
// runs: at the last of them the job fails instead of running again.
const maxCrashes = 3

// keepDone is how long finished jobs stay listed; failed ones stay until
// retried or dismissed.
const keepDone = 30 * 24 * time.Hour

// Job is one unit of background work.
type Job struct {
	ID   int64
	Kind string
	// Subject is what the job works on, such as a work's name; it may be
	// empty.
	Subject    string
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

// ErrYield is returned by a background job's handler that stops for other
// jobs waiting: it is queued again, to go on after them.
var ErrYield = errors.New("jobs: yield to waiting jobs")

// Runner stores and runs jobs.
type Runner struct {
	db       *sql.DB
	handlers map[string]Handler
	retries  map[string]func(context.Context, *Job) error
	// background lists the kinds run only when nothing else waits, as a
	// JSON array for the queries.
	background string
	wake       chan struct{}
}

// New returns a Runner using db. Register handlers before calling Run.
func New(db *sql.DB) *Runner {
	return &Runner{db: db, handlers: map[string]Handler{}, retries: map[string]func(context.Context, *Job) error{},
		background: "[]", wake: make(chan struct{}, 1)}
}

// Handle registers the handler for a kind of job.
func (r *Runner) Handle(kind string, h Handler) { r.handlers[kind] = h }

// HandleInBackground registers the handler for a kind of long job that
// runs after every other kind queued, however much earlier it was queued.
// Its handler asks Wanted between steps and returns ErrYield to let a job
// queued since go first: a library's analysis takes hours, an import a
// minute.
func (r *Runner) HandleInBackground(kind string, h Handler) {
	r.handlers[kind] = h
	var kinds []string
	_ = json.Unmarshal([]byte(r.background), &kinds)
	b, _ := json.Marshal(append(kinds, kind))
	r.background = string(b)
}

// Wanted reports whether a job not of a background kind is queued.
func (r *Runner) Wanted(ctx context.Context) bool {
	var wanted bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM jobs WHERE status = ?
		AND kind NOT IN (SELECT value FROM json_each(?)))`, Queued, r.background).Scan(&wanted)
	return err == nil && wanted
}

// OnRetry registers what to do before a failed job of a kind is queued
// again, such as forgetting what made it skip work it would otherwise
// fail on the same way.
func (r *Runner) OnRetry(kind string, f func(ctx context.Context, job *Job) error) {
	r.retries[kind] = f
}

// Enqueue stores a job about subject; Run picks it up.
func (r *Runner) Enqueue(ctx context.Context, kind, subject string, payload any) (int64, error) {
	if _, ok := r.handlers[kind]; !ok {
		return 0, fmt.Errorf("no handler for job kind %q", kind)
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO jobs (kind, subject, payload, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		kind, subject, string(data), Queued, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	r.poke()
	return res.LastInsertId()
}

func (r *Runner) poke() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// List returns the latest jobs, newest first: everything running or
// failed, the next queued ones to run, up to queued of them, and the latest
// finished, up to finished. more is how many queued ones it leaves out: a
// large import queues thousands.
func (r *Runner) List(ctx context.Context, queued, finished int) (list []*Job, more int, err error) {
	rows, err := r.db.QueryContext(ctx, selectJob+` WHERE status NOT IN (?, ?)
		UNION ALL SELECT * FROM (`+selectJob+` WHERE status = ? ORDER BY id LIMIT ?)
		UNION ALL SELECT * FROM (`+selectJob+` WHERE status = ? ORDER BY id DESC LIMIT ?)
		ORDER BY id DESC`, Done, Queued, Queued, queued, Done, finished)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, j)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE status = ?`, Queued).Scan(&more); err != nil {
		return nil, 0, err
	}
	return list, max(0, more-queued), nil
}

// CountFailed returns how many jobs failed and wait for the admin.
func (r *Runner) CountFailed(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE status = ?`, Failed).Scan(&n)
	return n, err
}

// Retry queues a failed job again, as new; handlers are safe to repeat.
func (r *Runner) Retry(ctx context.Context, id int64) error {
	job, err := r.Get(ctx, id)
	if err != nil {
		return err
	}
	if f := r.retries[job.Kind]; f != nil && job.Status == Failed {
		if err := f(ctx, job); err != nil {
			return err
		}
	}
	res, err := r.db.ExecContext(ctx, `UPDATE jobs SET status = ?, error = '', done_units = 0, total_units = 0,
		crashes = 0, created_at = ?, started_at = NULL, finished_at = NULL WHERE id = ? AND status = ?`,
		Queued, time.Now().Unix(), id, Failed)
	if err != nil {
		return err
	}
	if err := r.oneRow(ctx, res, id); err != nil {
		return err
	}
	r.poke()
	return nil
}

// Dismiss forgets a failed job the admin has seen.
func (r *Runner) Dismiss(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM jobs WHERE id = ? AND status = ?`, id, Failed)
	if err != nil {
		return err
	}
	return r.oneRow(ctx, res, id)
}

// oneRow turns a change that touched no failed job into the reason.
func (r *Runner) oneRow(ctx context.Context, res sql.Result, id int64) error {
	if n, err := res.RowsAffected(); err != nil || n == 1 {
		return err
	}
	if _, err := r.Get(ctx, id); err != nil {
		return err
	}
	return ErrNotFailed
}

// Prune forgets jobs that finished more than keepDone ago.
func (r *Runner) Prune(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM jobs WHERE status = ? AND finished_at < ?`,
		Done, time.Now().Add(-keepDone).Unix())
	return err
}

// progressEvery is how often a running job's progress is written.
const progressEvery = 500 * time.Millisecond

// ErrImporting is returned for a change that must wait until an import
// into the same item has placed its files.
var ErrImporting = apperr.New(apperr.Conflict, "import_busy")

// Idle returns ErrImporting while a job of kind whose payload names the
// item (its id, or the path it is placed from) in field is queued or
// running. A path compares in any case, as Windows names it.
func (r *Runner) Idle(ctx context.Context, kind, field string, id any) error {
	var busy bool
	if err := r.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM jobs WHERE kind = ? AND status IN (?, ?)
		AND fold(json_extract(payload, '$.' || ?)) = fold(?))`, kind, Queued, Running, field, id).Scan(&busy); err != nil {
		return err
	}
	if busy {
		return ErrImporting
	}
	return nil
}

// Sources lists the paths that queued and running jobs place files from.
func (r *Runner) Sources(ctx context.Context) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT json_extract(payload, '$.source') FROM jobs
		WHERE status IN (?, ?) AND json_valid(payload) AND json_type(payload, '$.source') = 'text'`, Queued, Running)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		if p != "" {
			out = append(out, p)
		}
	}
	return out, rows.Err()
}

// Recover queues again the jobs a crash left running; a stop queues its
// job itself. A job found running maxCrashes times fails instead. Call it
// at start, before Run and before anything enqueues, so a job that is
// already waiting is seen as waiting.
func (r *Runner) Recover(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `UPDATE jobs SET crashes = crashes + 1,
		status = CASE WHEN crashes + 1 >= ? THEN ? ELSE ? END,
		error = CASE WHEN crashes + 1 >= ? THEN ? ELSE '' END,
		finished_at = CASE WHEN crashes + 1 >= ? THEN ? END
		WHERE status = ?`,
		maxCrashes, Failed, Queued, maxCrashes, apperr.Encode(ErrCrashed), maxCrashes, time.Now().Unix(), Running)
	return err
}

// Run works through queued jobs until ctx is cancelled.
func (r *Runner) Run(ctx context.Context) {
	for {
		job, err := r.next(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("jobs: pick next", "err", err)
		}
		if job == nil {
			select {
			case <-ctx.Done():
				return
			case <-r.wake:
			case <-time.After(time.Minute):
			}
			continue
		}
		r.run(ctx, job)
	}
}

func (r *Runner) next(ctx context.Context) (*Job, error) {
	row := r.db.QueryRowContext(ctx, selectJob+` WHERE status = ?
		ORDER BY kind IN (SELECT value FROM json_each(?)), id LIMIT 1`, Queued, r.background)
	job, err := scanJob(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	now := time.Now()
	// Not marked running, it is not run: the list would show it waiting.
	// A job run before, stopped or cut short, starts its progress afresh.
	if _, err := r.db.ExecContext(ctx, `UPDATE jobs SET status = ?, started_at = ?, error = '', done_units = 0, total_units = 0
		WHERE id = ?`, Running, now.Unix(), job.ID); err != nil {
		return nil, err
	}
	job.Status, job.StartedAt, job.DoneUnits, job.TotalUnits = Running, &now, 0, 0
	return job, nil
}

func (r *Runner) run(ctx context.Context, job *Job) {
	// A copy reports every chunk it reads: write at most a few times a
	// second, and the first report of the end, so progress does not cost a
	// commit per 32 KB of a 4 GB file, even one that grew after it was
	// measured.
	var written time.Time
	var wroteEnd bool
	progress := func(done, total int) {
		job.DoneUnits, job.TotalUnits = done, total
		end := done >= total && !wroteEnd
		if !end && time.Since(written) < progressEvery {
			return
		}
		written, wroteEnd = time.Now(), wroteEnd || end
		if _, err := r.db.ExecContext(ctx, `UPDATE jobs SET done_units = ?, total_units = ? WHERE id = ?`,
			done, total, job.ID); err != nil && ctx.Err() == nil {
			slog.Error("jobs: progress", "job", job.ID, "err", err)
		}
	}
	// Stopping: the job is queued again for the next start as soon as the
	// stop begins, not once it has returned. Windows gives a service only
	// seconds when it shuts down; a job still running when hako is killed
	// would otherwise count as cut short by a crash.
	requeue := func() {
		if _, err := r.db.ExecContext(context.WithoutCancel(ctx), `UPDATE jobs SET status = ? WHERE id = ?`,
			Queued, job.ID); err != nil {
			slog.Error("jobs: requeue", "job", job.ID, "err", err)
		}
	}
	requeued := make(chan struct{})
	stopRequeue := context.AfterFunc(ctx, func() {
		defer close(requeued)
		requeue()
	})
	err := r.call(ctx, job, progress)
	if !stopRequeue() {
		<-requeued
		return
	}
	// The job can see the stop before the queueing above has begun: a
	// failure then is the stop's, not the job's.
	if err != nil && ctx.Err() != nil {
		requeue()
		return
	}
	if errors.Is(err, ErrYield) {
		if _, err := r.db.ExecContext(context.WithoutCancel(ctx), `UPDATE jobs SET status = ?, started_at = NULL
			WHERE id = ?`, Queued, job.ID); err != nil {
			slog.Error("jobs: requeue", "job", job.ID, "err", err)
		}
		return
	}
	status, msg := Done, ""
	if err != nil {
		status, msg = Failed, apperr.Encode(err)
		slog.Error("job failed", "job", job.ID, "kind", job.Kind, "err", err)
	}
	// A busy or full database is tried again, less and less often, until
	// the outcome is kept: a job left running would hold back edits to its
	// item and keep the tasks page polling. A stop puts it back in the
	// queue, for the next start to run again: left running, it would count
	// as a crash.
	wait := time.Second
	for try := 1; ; try++ {
		_, err := r.db.ExecContext(context.WithoutCancel(ctx),
			`UPDATE jobs SET status = ?, error = ?, finished_at = ?, done_units = ?, total_units = ? WHERE id = ?`,
			status, msg, time.Now().Unix(), job.DoneUnits, job.TotalUnits, job.ID)
		if err == nil {
			return
		}
		slog.Error("jobs: finish", "job", job.ID, "try", try, "err", err)
		select {
		case <-ctx.Done():
			requeue()
			return
		case <-time.After(wait):
		}
		wait = min(2*wait, time.Minute)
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

const selectJob = `SELECT id, kind, subject, payload, status, done_units, total_units, error,
	created_at, started_at, finished_at FROM jobs`

type scanner interface{ Scan(dest ...any) error }

func scanJob(s scanner) (*Job, error) {
	var (
		j                 Job
		payload, failure  string
		created           int64
		started, finished sql.NullInt64
	)
	if err := s.Scan(&j.ID, &j.Kind, &j.Subject, &payload, &j.Status, &j.DoneUnits, &j.TotalUnits, &failure,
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
