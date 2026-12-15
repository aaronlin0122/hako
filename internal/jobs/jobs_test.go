package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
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
	go func() { r.Run(ctx) }()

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
	go func() { r.Run(ctx); close(stopped) }()
	id, _ := r.Enqueue(ctx, "slow", "慢", nil)
	<-started
	cancel()
	<-stopped
	if j, _ := r.Get(context.Background(), id); j.Status != Queued {
		t.Fatalf("after stop: %s", j.Status)
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	if err := r.Recover(ctx2); err != nil {
		t.Fatal(err)
	}
	go func() { r.Run(ctx2) }()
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
	go func() { r.Run(ctx) }()

	retried := 0
	r.OnRetry("flaky", func(context.Context, *Job) error {
		retried++
		return nil
	})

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
	if retried != 1 {
		t.Errorf("retry hook ran %d times, want once: only for the failed job", retried)
	}

	fail = true
	failed, _ := r.Enqueue(ctx, "flaky", "芙莉蓮", nil)
	waitFor(t, r, failed, Failed)
	list, _, err := r.List(ctx, 10, 10)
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

// A job reporting every chunk of a copy writes a few times a second, and
// what it last reported is what the finished job shows.
// A job is queued again as soon as a stop begins, so a stop cut short by
// Windows shutting down does not count as a crash.
func TestStopQueuesBeforeTheJobReturns(t *testing.T) {
	r := newRunner(t)
	started, release := make(chan struct{}), make(chan struct{})
	r.Handle("stubborn", func(context.Context, *Job, Progress) error {
		close(started)
		<-release // does not watch for the stop
		return nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { r.Run(ctx); close(stopped) }()
	id, _ := r.Enqueue(ctx, "stubborn", "", nil)
	<-started
	cancel()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if j, _ := r.Get(context.Background(), id); j.Status == Queued {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("not queued again while the job still ran")
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(release)
	<-stopped
	if j, _ := r.Get(context.Background(), id); j.Status != Queued {
		t.Fatalf("after stop: %s", j.Status)
	}
}

func TestProgressWrittenSparingly(t *testing.T) {
	r := newRunner(t)
	writes := make(chan int, 1)
	r.Handle("copy", func(ctx context.Context, j *Job, p Progress) error {
		for i := range 10000 {
			p(i, 10001) // never the whole: the last step lands with the finish
		}
		var n int
		if err := r.db.QueryRowContext(ctx, `SELECT done_units FROM jobs WHERE id = ?`, j.ID).Scan(&n); err != nil {
			return err
		}
		// A source that grew after it was measured goes past its total.
		for i := range 10000 {
			p(i, 100)
		}
		var past int
		if err := r.db.QueryRowContext(ctx, `SELECT done_units FROM jobs WHERE id = ?`, j.ID).Scan(&past); err != nil {
			return err
		}
		if past == 9999 {
			t.Error("every step past the total written")
		}
		writes <- n
		return nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { r.Run(ctx) }()
	id, _ := r.Enqueue(ctx, "copy", "", nil)
	j := waitFor(t, r, id, Done)
	if n := <-writes; n == 9999 {
		t.Error("every step written")
	}
	if j.DoneUnits != 9999 || j.TotalUnits != 100 {
		t.Errorf("finished at %d/%d", j.DoneUnits, j.TotalUnits)
	}
}

func TestIdle(t *testing.T) {
	r := newRunner(t)
	ctx := context.Background()
	r.Handle("item.import", func(context.Context, *Job, Progress) error { return nil })
	if _, err := r.Enqueue(ctx, "item.import", "", map[string]int64{"itemId": 3}); err != nil {
		t.Fatal(err)
	}
	if err := r.Idle(ctx, "item.import", "itemId", 3); !errors.Is(err, ErrImporting) {
		t.Errorf("queued import: %v", err)
	}
	if err := r.Idle(ctx, "item.import", "itemId", 4); err != nil {
		t.Errorf("another item: %v", err)
	}
	if _, err := r.Enqueue(ctx, "item.import", "", map[string]string{"source": `D:\DL\Ä`}); err != nil {
		t.Fatal(err)
	}
	if err := r.Idle(ctx, "item.import", "source", `d:\dl\ä`); !errors.Is(err, ErrImporting) {
		t.Errorf("a path spelled in another case: %v", err)
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() { r.Run(runCtx) }()
	waitFor(t, r, 2, Done)
	if err := r.Idle(ctx, "item.import", "itemId", 3); err != nil {
		t.Errorf("finished import: %v", err)
	}
}

// The list shows the queued jobs next to run, and counts the rest.
func TestListQueued(t *testing.T) {
	r := newRunner(t)
	ctx := context.Background()
	r.Handle("item.import", func(context.Context, *Job, Progress) error { return nil })
	for range 3 {
		if _, err := r.Enqueue(ctx, "item.import", "", nil); err != nil {
			t.Fatal(err)
		}
	}
	list, more, err := r.List(ctx, 2, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != 2 || list[1].ID != 1 || more != 1 {
		t.Fatalf("list %+v, %d more", list, more)
	}
}

// A background job runs after the others queued, and stops for one queued
// while it runs, to go on after it.
func TestBackgroundYields(t *testing.T) {
	r := newRunner(t)
	ctx := context.Background()
	var (
		mu    sync.Mutex
		order []string
	)
	note := func(s string) {
		mu.Lock()
		defer mu.Unlock()
		order = append(order, s)
	}
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	r.HandleInBackground("library.analyze", func(ctx context.Context, _ *Job, _ Progress) error {
		note("analyze")
		select {
		case started <- struct{}{}:
			<-release
		default:
		}
		if r.Wanted(ctx) {
			return ErrYield
		}
		return nil
	})
	r.Handle("item.import", func(context.Context, *Job, Progress) error { note("import"); return nil })
	analyze, _ := r.Enqueue(ctx, "library.analyze", "", nil)
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() { r.Run(runCtx) }()
	<-started
	imp, _ := r.Enqueue(ctx, "item.import", "", nil)
	close(release)
	waitFor(t, r, imp, Done)
	waitFor(t, r, analyze, Done)
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(order, ",") != "analyze,import,analyze" {
		t.Fatalf("ran %v", order)
	}
}

func TestJobIDsAreNotReused(t *testing.T) {
	r := newRunner(t)
	r.Handle("broken", func(context.Context, *Job, Progress) error { return errBroken })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { r.Run(ctx) }()
	first, err := r.Enqueue(ctx, "broken", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, r, first, Failed)
	if err := r.Dismiss(ctx, first); err != nil {
		t.Fatal(err)
	}
	// A page still showing the dismissed job must not reach this one.
	next, err := r.Enqueue(ctx, "broken", "", nil)
	if err != nil || next == first {
		t.Fatalf("new job id %d after dismissing %d: %v", next, first, err)
	}
}

func TestJobThatKeepsCrashingFails(t *testing.T) {
	r := newRunner(t)
	r.Handle("crash", func(context.Context, *Job, Progress) error { return nil })
	ctx := context.Background()
	id, _ := r.Enqueue(ctx, "crash", "當機", nil)
	crash := func() {
		t.Helper()
		// What a crash leaves: the job marked running, nothing after.
		if _, err := r.db.Exec(`UPDATE jobs SET status = ? WHERE id = ?`, Running, id); err != nil {
			t.Fatal(err)
		}
		if err := r.Recover(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for range maxCrashes - 1 {
		crash()
		if j, _ := r.Get(ctx, id); j.Status != Queued {
			t.Fatalf("after a crash: %s", j.Status)
		}
	}
	crash()
	j, _ := r.Get(ctx, id)
	if j.Status != Failed || j.Error == nil || j.Error.Code != ErrCrashed.Code || j.FinishedAt == nil {
		t.Fatalf("after %d crashes: %+v", maxCrashes, j)
	}

	// Retried, it has its tries back.
	if err := r.Retry(ctx, id); err != nil {
		t.Fatal(err)
	}
	crash()
	if j, _ := r.Get(ctx, id); j.Status != Queued {
		t.Fatalf("retried, then a crash: %s", j.Status)
	}
}
