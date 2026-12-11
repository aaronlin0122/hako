package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/db"
)

var errBroken = apperr.New(apperr.Internal, "test_broken").With("part", "wheel")

func newRunner(t *testing.T) *Runner {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "hako.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return New(conn)
}

func waitFor(t *testing.T, r *Runner, id int64, status string) *Job {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		j, err := r.Get(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if j.Status == status {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job %d never reached %s", id, status)
	return nil
}

func TestRunsJobsAndRecordsOutcome(t *testing.T) {
	r := newRunner(t)
	r.Handle("ok", func(_ context.Context, j *Job, p Progress) error {
		var n int
		if err := json.Unmarshal(j.Payload, &n); err != nil {
			return err
		}
		p(n, n)
		return nil
	})
	r.Handle("bad", func(context.Context, *Job, Progress) error { return errBroken })
	r.Handle("panic", func(context.Context, *Job, Progress) error { panic("oops") })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = r.Run(ctx) }()

	ok, _ := r.Enqueue(ctx, "ok", "好", 3)
	bad, _ := r.Enqueue(ctx, "bad", "壞", nil)
	pan, _ := r.Enqueue(ctx, "panic", "炸", nil)

	if j := waitFor(t, r, ok, Done); j.DoneUnits != 3 || j.TotalUnits != 3 || j.FinishedAt == nil {
		t.Errorf("ok job: %+v", j)
	}
	if j := waitFor(t, r, bad, Failed); j.Error == nil || !errors.Is(j.Error, errBroken) || j.Error.Params["part"] != "wheel" {
		t.Errorf("bad job error = %v", j.Error)
	}
	if j := waitFor(t, r, pan, Failed); j.Error != apperr.ErrInternal {
		t.Errorf("panicked job error = %v", j.Error)
	}

	if _, err := r.Enqueue(ctx, "unknown", "", nil); err == nil {
		t.Error("enqueued a job with no handler")
	}
	if _, err := r.Get(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing job: %v", err)
	}
}

func TestRestartRunsInterruptedJobAgain(t *testing.T) {
	r := newRunner(t)
	calls := 0
	started := make(chan struct{})
	r.Handle("slow", func(ctx context.Context, _ *Job, _ Progress) error {
		calls++
		if calls == 1 {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { _ = r.Run(ctx); close(stopped) }()
	id, _ := r.Enqueue(ctx, "slow", "慢", nil)
	<-started
	cancel()
	<-stopped
	if j, _ := r.Get(context.Background(), id); j.Status != Running {
		t.Fatalf("after stop: %s", j.Status)
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	go func() { _ = r.Run(ctx2) }()
	waitFor(t, r, id, Done)
	if calls != 2 {
		t.Errorf("calls = %d", calls)
	}
}

func TestListRetryDismissPrune(t *testing.T) {
	r := newRunner(t)
	fail := true
	r.Handle("flaky", func(context.Context, *Job, Progress) error {
		if fail {
			return errBroken
		}
		return nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = r.Run(ctx) }()

	done, _ := r.Enqueue(ctx, "flaky", "", nil)
	waitFor(t, r, done, Failed)
	fail = false
	if err := r.Retry(ctx, done); err != nil {
		t.Fatal(err)
	}
	waitFor(t, r, done, Done)
	if err := r.Retry(ctx, done); !errors.Is(err, ErrNotFailed) {
		t.Errorf("retrying a finished job: %v", err)
	}
	if err := r.Retry(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("retrying an unknown job: %v", err)
	}

	fail = true
	failed, _ := r.Enqueue(ctx, "flaky", "芙莉蓮", nil)
	waitFor(t, r, failed, Failed)
	list, err := r.List(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != failed || list[0].Subject != "芙莉蓮" || list[1].ID != done {
		t.Fatalf("list = %+v", list)
	}
	if n, _ := r.CountFailed(ctx); n != 1 {
		t.Errorf("failed = %d", n)
	}
	if err := r.Dismiss(ctx, done); !errors.Is(err, ErrNotFailed) {
		t.Errorf("dismissing a finished job: %v", err)
	}
	if err := r.Dismiss(ctx, failed); err != nil {
		t.Fatal(err)
	}
	if n, _ := r.CountFailed(ctx); n != 0 {
		t.Errorf("failed after dismiss = %d", n)
	}

	// A finished job is forgotten after a month.
	if _, err := r.db.Exec(`UPDATE jobs SET finished_at = ? WHERE id = ?`, time.Now().Add(-31*24*time.Hour).Unix(), done); err != nil {
		t.Fatal(err)
	}
	if err := r.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Get(ctx, done); !errors.Is(err, ErrNotFound) {
		t.Errorf("old job still there: %v", err)
	}
}
