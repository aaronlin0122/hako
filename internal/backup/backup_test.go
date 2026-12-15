package backup

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/secret"
)

// Keys as secret.key holds them outside Windows, where it is not sealed.
const (
	testKey = "key-key-key-key-key-key-key-key!"
	newKey  = "new-new-new-new-new-new-new-key!"
	liveKey = "live-live-live-live-live-livekey"
)

type fixture struct {
	svc  *Service
	conn *sql.DB
	data string
	now  time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	data := t.TempDir()
	conn, err := db.Open(filepath.Join(data, "hako.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	os.WriteFile(filepath.Join(data, secretFile), []byte(testKey), 0o600)
	os.MkdirAll(filepath.Join(data, "certs"), 0o700)
	os.WriteFile(filepath.Join(data, "certs", "example.com"), []byte("cert"), 0o600)
	os.MkdirAll(filepath.Join(data, "covers"), 0o700)
	os.WriteFile(filepath.Join(data, "covers", "1.jpg"), []byte("cover"), 0o600)
	box, err := secret.OpenBox(data)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{conn: conn, data: data, now: time.Date(2026, 12, 11, 4, 0, 0, 0, time.Local)}
	f.svc = New(Options{DB: conn, DataDir: data, CertDir: filepath.Join(data, "certs"), CoverDir: filepath.Join(data, "covers"),
		Box: box, Now: func() time.Time { return f.now }})
	return f
}

func TestSnapshot(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := f.svc.Snapshot(ctx, Manual); !errors.Is(err, ErrNoDir) {
		t.Fatalf("without a folder: %v", err)
	}
	if _, err := f.conn.Exec(`INSERT INTO settings (key, value) VALUES ('marker', 'kept')`); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	st, err := f.svc.SetDir(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.Dir != dir || len(st.Copies) != 0 {
		t.Fatalf("status = %+v", st)
	}
	c, err := f.svc.Snapshot(ctx, Manual)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "2026-12-11_040000-manual" || c.Size == 0 {
		t.Errorf("copy = %+v", c)
	}
	copyDir := filepath.Join(dir, DatabaseDir, c.Name)
	if b, _ := os.ReadFile(filepath.Join(copyDir, secretFile)); string(b) != testKey {
		t.Errorf("secret.key = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(copyDir, "covers", "1.jpg")); string(b) != "cover" {
		t.Errorf("cover in copy = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(copyDir, "certs", "example.com")); string(b) != "cert" {
		t.Errorf("certificate = %q", b)
	}
	snap, err := sql.Open("sqlite", "file:"+filepath.Join(copyDir, dbFile)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer snap.Close()
	var v string
	if err := snap.QueryRow(`SELECT value FROM settings WHERE key = 'marker'`).Scan(&v); err != nil || v != "kept" {
		t.Errorf("snapshot marker = %q, %v", v, err)
	}

	st = f.svc.Status(ctx)
	if len(st.Copies) != 1 || st.LastError != nil || st.Running || !st.SameDisk {
		// Temp folders share the test machine's disk.
		t.Errorf("status after a copy = %+v", st)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, DatabaseDir, ".tmp-*")); len(left) != 0 {
		t.Errorf("temporary folders left: %v", left)
	}

	// A copy in the same second takes the next one; what a stopped hako
	// left half made goes.
	os.MkdirAll(filepath.Join(dir, DatabaseDir, ".tmp-2026-12-10_040000-daily", "certs"), 0o755)
	c, err = f.svc.Snapshot(ctx, Manual)
	if err != nil || c.Name != "2026-12-11_040001-manual" {
		t.Errorf("second copy in a second = %+v, %v", c, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, DatabaseDir, ".tmp-*")); len(left) != 0 {
		t.Errorf("unfinished folders left: %v", left)
	}
}

func TestSetDir(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := f.svc.SetDir(ctx, "relative"); !errors.Is(err, ErrDirNotAbsolute) {
		t.Errorf("relative: %v", err)
	}
	if _, err := f.svc.SetDir(ctx, filepath.Join(f.data, "backups")); !errors.Is(err, ErrDirInData) {
		t.Errorf("inside the data folder: %v", err)
	}
	lib := t.TempDir()
	f.svc.opts.Library = func(context.Context) string { return lib }
	if _, err := f.svc.SetDir(ctx, filepath.Join(lib, "軟體", "備份")); !errors.Is(err, ErrDirInFiles) {
		t.Fatalf("inside the resources: %v", err)
	}
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o644)
	if _, err := f.svc.SetDir(ctx, file); !errors.Is(err, ErrDirUnwritable) {
		t.Errorf("a file: %v", err)
	}
	if _, err := f.svc.SetDir(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if st, err := f.svc.SetDir(ctx, ""); err != nil || st.Dir != "" {
		t.Errorf("turning off: %+v, %v", st, err)
	}
}

func TestPrune(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	dir := t.TempDir()
	if _, err := f.svc.SetDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	// A daily copy for 400 days, and a copy before an update 20 days ago.
	start := f.now.AddDate(0, 0, -400)
	var update string
	for d := 0; d <= 400; d++ {
		f.now = start.AddDate(0, 0, d)
		kind := Daily
		if d == 380 {
			kind = Update
		}
		c, err := f.svc.Snapshot(ctx, kind)
		if err != nil {
			t.Fatal(err)
		}
		if kind == Update {
			update = c.Name
		}
	}
	copies, err := list(filepath.Join(dir, DatabaseDir))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, c := range copies {
		names[c.Name] = true
	}
	if !names[update] {
		t.Error("the copy made before an update was removed within 30 days")
	}
	// 7 days, then weekly and monthly ones: the end of each of the 5 months
	// before this one is the oldest.
	if len(copies) < 13 || len(copies) > 18 {
		t.Errorf("%d copies kept", len(copies))
	}
	oldest := copies[len(copies)-1].At
	if age := f.now.Sub(oldest); age < 120*24*time.Hour || age > 160*24*time.Hour {
		t.Errorf("oldest copy is %v old", age)
	}
}

func TestPruneKeepsTheMorningsCopy(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	dir := t.TempDir()
	if _, err := f.svc.SetDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	f.now = time.Date(2026, 12, 11, 4, 0, 0, 0, time.Local)
	morning, err := f.svc.Snapshot(ctx, Daily)
	if err != nil {
		t.Fatal(err)
	}
	// Later that day, after a mistake, one made by hand to be safe.
	f.now = f.now.Add(6 * time.Hour)
	if _, err := f.svc.Snapshot(ctx, Manual); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, DatabaseDir, morning.Name)); err != nil {
		t.Fatalf("the morning's copy went: %v", err)
	}
	// The clock set back years: the copy just made is not the one to go.
	f.now = time.Date(2020, 1, 1, 4, 0, 0, 0, time.Local)
	old, err := f.svc.Snapshot(ctx, Daily)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, DatabaseDir, old.Name)); err != nil {
		t.Fatalf("the copy just made went: %v", err)
	}
}

func TestUntilNext(t *testing.T) {
	f := newFixture(t)
	f.now = time.Date(2026, 12, 11, 3, 30, 0, 0, time.Local)
	if got := f.svc.untilNext(); got != 30*time.Minute {
		t.Errorf("before 4:00: %v", got)
	}
	f.now = time.Date(2026, 12, 11, 4, 0, 0, 0, time.Local)
	if got := f.svc.untilNext(); got != 24*time.Hour {
		t.Errorf("at 4:00: %v", got)
	}
}

func TestSnapshotDamagedDatabase(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := f.svc.SetDir(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	// An index that no longer matches its table, as a crash can leave one.
	for _, q := range []string{
		`CREATE TABLE damaged (a TEXT, b TEXT)`,
		`CREATE INDEX damaged_a ON damaged (a)`,
		`INSERT INTO damaged VALUES ('1', 'x'), ('2', 'y')`,
		`PRAGMA writable_schema = ON`,
		`UPDATE sqlite_schema SET sql = 'CREATE INDEX damaged_a ON damaged (b)' WHERE name = 'damaged_a'`,
		`PRAGMA writable_schema = RESET`,
	} {
		if _, err := f.conn.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if !errors.Is(integrity(ctx, f.conn), errDamaged) {
		t.Fatal("the database is not damaged")
	}
	if _, err := f.svc.Snapshot(ctx, Manual); !errors.Is(err, ErrDatabaseDamaged) {
		t.Fatalf("snapshot of a damaged database: %v", err)
	}
	// A check cut short is not damage.
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if err := integrity(gone, f.conn); err == nil || errors.Is(err, errDamaged) {
		t.Errorf("check of a cancelled request: %v", err)
	}
}

func TestBeforeUpdate(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	// No folder: the one copy in the data folder, made once a start: a
	// second change in the same start does not copy over the first.
	for i := range 2 {
		if err := f.svc.BeforeUpdate(ctx); err != nil {
			t.Fatal(err)
		}
		if err := check(ctx, filepath.Join(f.data, localCopyFile)); err != nil {
			t.Fatalf("local copy: %v", err)
		}
		if i == 0 {
			if _, err := f.conn.Exec(`INSERT INTO settings (key, value) VALUES ('migrated', '1')`); err != nil {
				t.Fatal(err)
			}
		}
	}
	local, err := db.Open(filepath.Join(f.data, localCopyFile))
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := local.QueryRow(`SELECT COUNT(*) FROM settings WHERE key = 'migrated'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("the local copy holds the later change: %d, %v", n, err)
	}
	local.Close()
	// The next start makes its own.
	if err := New(f.svc.opts).localCopy(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SetDir(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.BeforeUpdate(ctx); err != nil {
		t.Fatal(err)
	}
	// The update from the site made one moments ago: no second.
	f.now = f.now.Add(time.Minute)
	if err := f.svc.BeforeUpdate(ctx); err != nil {
		t.Fatal(err)
	}
	if st := f.svc.Status(ctx); len(st.Copies) != 1 || st.Copies[0].Kind != Update {
		t.Fatalf("copies = %+v, want one update copy", st.Copies)
	}
	// A later update makes its own.
	f.now = f.now.Add(recentUpdate)
	if err := f.svc.BeforeUpdate(ctx); err != nil {
		t.Fatal(err)
	}
	if st := f.svc.Status(ctx); len(st.Copies) != 2 {
		t.Fatalf("copies = %+v, want two", st.Copies)
	}
}

// An update copy waits for the copy being made; others do not.
func TestUpdateCopyWaits(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := f.svc.SetDir(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	f.svc.mu.Lock()
	f.svc.running = true
	f.svc.mu.Unlock()
	if _, err := f.svc.Snapshot(ctx, Manual); !errors.Is(err, ErrBusy) {
		t.Fatalf("manual copy while busy: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := f.svc.Snapshot(ctx, Update)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("update copy did not wait: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	f.svc.mu.Lock()
	f.svc.running = false
	f.svc.mu.Unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	f.svc.mu.Lock()
	f.svc.running = true
	f.svc.mu.Unlock()
	stopped, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	if _, err := f.svc.Snapshot(stopped, Update); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("stopped while waiting: %v", err)
	}
}

// A copy in a folder whose name SQLite would otherwise decode or cut short.
func TestCheckOddFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "50% off?#")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	made := filepath.Join(t.TempDir(), "a.db")
	conn, err := sql.Open("sqlite", made)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`CREATE TABLE t (x)`); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	path := filepath.Join(dir, "a.db")
	if err := os.Rename(made, path); err != nil {
		t.Fatal(err)
	}
	if err := check(context.Background(), path); err != nil {
		t.Fatalf("check: %v", err)
	}
}
