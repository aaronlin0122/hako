package backup

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronlin0122/hako/internal/db"
)

func TestRestore(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	certDir, coverDir := filepath.Join(f.data, "certs"), filepath.Join(f.data, "covers")
	if _, err := f.svc.SetDir(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	f.conn.Exec(`INSERT INTO settings (key, value) VALUES ('marker', 'old')`)
	c, err := f.svc.Snapshot(ctx, Manual)
	if err != nil {
		t.Fatal(err)
	}
	// What changes after the copy is what the restore takes back.
	f.conn.Exec(`UPDATE settings SET value = 'new' WHERE key = 'marker'`)
	os.WriteFile(filepath.Join(f.data, secretFile), []byte(newKey), 0o600)
	os.WriteFile(filepath.Join(certDir, "example.com"), []byte("new cert"), 0o600)
	os.WriteFile(filepath.Join(coverDir, "1.jpg"), []byte("new cover"), 0o600)
	os.WriteFile(filepath.Join(coverDir, "2.jpg"), []byte("later cover"), 0o600)

	if err := f.svc.ScheduleRestore(ctx, "../../etc", ""); !errors.Is(err, ErrNoSuchCopy) {
		t.Fatalf("a name that is no copy: %v", err)
	}
	if err := f.svc.ScheduleRestore(ctx, "2020-01-01_000000-daily", ""); !errors.Is(err, ErrNoSuchCopy) {
		t.Fatalf("a copy that is not there: %v", err)
	}
	if err := f.svc.ScheduleRestore(ctx, c.Name, ""); err != nil {
		t.Fatal(err)
	}
	if !f.svc.Status(ctx).RestorePending {
		t.Fatal("not pending")
	}
	if err := f.svc.ScheduleRestore(ctx, c.Name, ""); !errors.Is(err, ErrRestorePending) {
		t.Fatalf("twice: %v", err)
	}

	// The next start: the database is closed before it is replaced.
	f.conn.Close()
	r, err := ApplyPending(f.data, certDir, coverDir)
	if err != nil {
		t.Fatal(err)
	}
	if r == nil || r.Name != c.Name || !strings.HasPrefix(filepath.Base(r.Aside), AsidePrefix) {
		t.Fatalf("restored = %+v", r)
	}
	if r2, err := ApplyPending(f.data, certDir, coverDir); r2 != nil || err != nil {
		t.Fatalf("applied twice: %v, %v", r2, err)
	}
	if b, _ := os.ReadFile(filepath.Join(f.data, secretFile)); string(b) != testKey {
		t.Errorf("secret.key = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(certDir, "example.com")); string(b) != "cert" {
		t.Errorf("certificate = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(coverDir, "1.jpg")); string(b) != "cover" {
		t.Errorf("cover = %q", b)
	}
	if _, err := os.Stat(filepath.Join(coverDir, "2.jpg")); err == nil {
		t.Error("a cover added after the copy is still in place")
	}
	if b, _ := os.ReadFile(filepath.Join(r.Aside, secretFile)); string(b) != newKey {
		t.Errorf("kept secret.key = %q", b)
	}
	if exists(filepath.Join(f.data, movedFile)) {
		t.Error("a copy made here holds its backups back")
	}

	conn, err := db.Open(filepath.Join(f.data, dbFile))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var v string
	if err := conn.QueryRow(`SELECT value FROM settings WHERE key = 'marker'`).Scan(&v); err != nil || v != "old" {
		t.Fatalf("marker = %q, %v", v, err)
	}
	kept, err := db.Open(filepath.Join(r.Aside, dbFile))
	if err != nil {
		t.Fatal(err)
	}
	defer kept.Close()
	if err := kept.QueryRow(`SELECT value FROM settings WHERE key = 'marker'`).Scan(&v); err != nil || v != "new" {
		t.Fatalf("kept marker = %q, %v", v, err)
	}

	svc := New(Options{DB: conn, DataDir: f.data, CertDir: certDir})
	if err := svc.NoteRestored(ctx, r); err != nil {
		t.Fatal(err)
	}
	if st := svc.Status(ctx); st.Restored == nil || st.Restored.Name != c.Name || st.RestorePending {
		t.Fatalf("status = %+v", st)
	}
}

func TestRestoreRefusesBrokenCopy(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	from := t.TempDir()
	os.WriteFile(filepath.Join(from, dbFile), []byte("not a database"), 0o600)
	if err := SchedulePending(ctx, f.data, from, "x", ""); !errors.Is(err, ErrCheckFailed) {
		t.Fatalf("broken copy: %v", err)
	}
	if r, err := ApplyPending(f.data, filepath.Join(f.data, "certs"), filepath.Join(f.data, "covers")); r != nil || err != nil {
		t.Fatalf("nothing pending: %v, %v", r, err)
	}
}

func TestRestorePutsBackOnFailure(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	from := t.TempDir()
	if err := copyFile(context.Background(), filepath.Join(f.data, dbFile), filepath.Join(from, dbFile)); err != nil {
		t.Fatal(err)
	}
	if err := SchedulePending(ctx, f.data, from, "x", ""); err != nil {
		t.Fatal(err)
	}
	// The copy goes before the next start.
	os.RemoveAll(from)
	f.conn.Close()
	if _, err := ApplyPending(f.data, filepath.Join(f.data, "certs"), filepath.Join(f.data, "covers")); !errors.Is(err, ErrRestoreFailed) {
		t.Fatalf("missing copy: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(f.data, secretFile)); string(b) != testKey {
		t.Errorf("secret.key not put back: %q", b)
	}
	if _, err := os.Stat(filepath.Join(f.data, dbFile)); err != nil {
		t.Errorf("database not put back: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(f.data, "certs", "example.com")); string(b) != "cert" {
		t.Errorf("certificate not put back: %q", b)
	}
	if _, err := os.Stat(filepath.Join(f.data, pendingFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a failed restore is still recorded: %v", err)
	}
}

// TestRestoreAfterACrash starts again from a restore cut off after the live
// database was moved aside: the record is still there, and the copy goes in.
func TestRestoreAfterACrash(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	from := t.TempDir()
	if err := copyFile(ctx, filepath.Join(f.data, dbFile), filepath.Join(from, dbFile)); err != nil {
		t.Fatal(err)
	}
	if err := SchedulePending(ctx, f.data, from, "x", ""); err != nil {
		t.Fatal(err)
	}
	f.conn.Close()
	// What the cut-off start left: the database moved aside, half a stage.
	if err := os.Rename(filepath.Join(f.data, dbFile), filepath.Join(f.data, "moved.db")); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(f.data, stagingDir), 0o700)
	os.WriteFile(filepath.Join(f.data, stagingDir, dbFile), []byte("half"), 0o600)

	if r, err := ApplyPending(f.data, filepath.Join(f.data, "certs"), filepath.Join(f.data, "covers")); err != nil || r == nil {
		t.Fatalf("restore after a crash = %v, %v", r, err)
	}
	if err := check(ctx, filepath.Join(f.data, dbFile)); err != nil {
		t.Errorf("restored database: %v", err)
	}
	for _, name := range []string{pendingFile, stagingDir} {
		if _, err := os.Stat(filepath.Join(f.data, name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s left: %v", name, err)
		}
	}
}

// TestRestoreCutShortAndCopyGone starts after a restore was cut off once
// the live files were moved aside, with the copy no longer there: the live
// files go back, and hako does not start on an empty database.
func TestRestoreCutShortAndCopyGone(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := f.conn.Exec(`INSERT INTO settings (key, value) VALUES ('marker', 'live')`); err != nil {
		t.Fatal(err)
	}
	from := t.TempDir()
	if err := copyFile(ctx, filepath.Join(f.data, dbFile), filepath.Join(from, dbFile)); err != nil {
		t.Fatal(err)
	}
	if err := SchedulePending(ctx, f.data, from, "x", ""); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(from)
	f.conn.Close()
	// An older restore's folder of replaced files, which is not taken back.
	older := filepath.Join(f.data, AsidePrefix+"2026-12-12_040000")
	os.MkdirAll(older, 0o700)
	if err := copyFile(ctx, filepath.Join(f.data, dbFile), filepath.Join(older, dbFile)); err != nil {
		t.Fatal(err)
	}
	// Cut short after moving the live files to the folder it recorded.
	aside := filepath.Join(f.data, AsidePrefix+"2026-12-11_040000")
	os.MkdirAll(aside, 0o700)
	record := filepath.Join(f.data, pendingFile)
	var p pending
	if data, err := os.ReadFile(record); err != nil || json.Unmarshal(data, &p) != nil {
		t.Fatal(err)
	}
	p.Aside = aside
	data, _ := json.Marshal(p)
	if err := os.WriteFile(record, data, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{dbFile, secretFile} {
		if err := os.Rename(filepath.Join(f.data, name), filepath.Join(aside, name)); err != nil {
			t.Fatal(err)
		}
	}
	os.Remove(filepath.Join(f.data, dbFile+"-wal"))
	os.Remove(filepath.Join(f.data, dbFile+"-shm"))

	if _, err := ApplyPending(f.data, filepath.Join(f.data, "certs"), filepath.Join(f.data, "covers")); err == nil {
		t.Fatal("a copy that is gone was restored")
	}
	if !exists(filepath.Join(older, dbFile)) {
		t.Error("an older restore's database was taken back")
	}
	for _, name := range []string{dbFile, secretFile} {
		if !exists(filepath.Join(f.data, name)) {
			t.Errorf("%s not put back", name)
		}
	}
	conn, err := db.Open(filepath.Join(f.data, dbFile))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var v string
	if err := conn.QueryRow(`SELECT value FROM settings WHERE key = 'marker'`).Scan(&v); err != nil || v != "live" {
		t.Errorf("marker = %q, %v; want the live database back", v, err)
	}
	if LiveMissing(f.data) {
		t.Error("live files reported missing")
	}
}

// A restore cut short after it had put the copy's database in place, but
// not yet the rest, is undone whole before it runs again: the live
// database comes back, not a mix of the copy's database and the live key.
func TestRestoreCutShortAfterPlacing(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := f.conn.Exec(`INSERT INTO settings (key, value) VALUES ('marker', 'live')`); err != nil {
		t.Fatal(err)
	}
	from := t.TempDir()
	if err := copyFile(ctx, filepath.Join(f.data, dbFile), filepath.Join(from, dbFile)); err != nil {
		t.Fatal(err)
	}
	if err := SchedulePending(ctx, f.data, from, "x", ""); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(from) // the copy cannot be brought in again
	f.conn.Close()
	aside := filepath.Join(f.data, AsidePrefix+"2026-12-11_040000")
	os.MkdirAll(aside, 0o700)
	record := filepath.Join(f.data, pendingFile)
	var p pending
	if data, err := os.ReadFile(record); err != nil || json.Unmarshal(data, &p) != nil {
		t.Fatal(err)
	}
	p.Aside = aside
	data, _ := json.Marshal(p)
	if err := os.WriteFile(record, data, 0o600); err != nil {
		t.Fatal(err)
	}
	covers := filepath.Join(f.data, "covers")
	os.MkdirAll(covers, 0o700)
	os.WriteFile(filepath.Join(covers, "1.jpg"), []byte("cover"), 0o600)
	for _, name := range []string{dbFile, secretFile, "covers"} {
		if err := os.Rename(filepath.Join(f.data, name), filepath.Join(aside, name)); err != nil {
			t.Fatal(err)
		}
	}
	os.Remove(filepath.Join(f.data, dbFile+"-wal"))
	os.Remove(filepath.Join(f.data, dbFile+"-shm"))
	// The copy's database went in; the key and covers had not yet.
	if err := os.WriteFile(filepath.Join(f.data, dbFile), []byte("the copy's"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := ApplyPending(f.data, filepath.Join(f.data, "certs"), covers); err == nil {
		t.Fatal("a copy that is gone was restored")
	}
	// What stood in its place is kept, not deleted: had the record outlived
	// a restore that finished, it would be everything since.
	if b, err := os.ReadFile(filepath.Join(aside+"-taken-back", dbFile)); err != nil || string(b) != "the copy's" {
		t.Errorf("the database taken back from was not kept: %q, %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(covers, "1.jpg")); err != nil || string(b) != "cover" {
		t.Errorf("covers not put back: %q %v", b, err)
	}
	conn, err := db.Open(filepath.Join(f.data, dbFile))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var v string
	if err := conn.QueryRow(`SELECT value FROM settings WHERE key = 'marker'`).Scan(&v); err != nil || v != "live" {
		t.Errorf("marker = %q, %v; want the live database back", v, err)
	}
	if LiveMissing(f.data) || exists(aside) {
		t.Error("live files missing, or the emptied folder left")
	}
}

// A restore of a folder whose database is gone, that fails, does not
// bring back another restore's replaced database, and says hako must not
// start.
func TestRestoreFailingWithNoDatabase(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	from := t.TempDir()
	if err := copyFile(ctx, filepath.Join(f.data, dbFile), filepath.Join(from, dbFile)); err != nil {
		t.Fatal(err)
	}
	if err := SchedulePending(ctx, f.data, from, "x", ""); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(from)
	f.conn.Close()
	older := filepath.Join(f.data, AsidePrefix+"2026-11-01_040000")
	os.MkdirAll(older, 0o700)
	for _, name := range []string{dbFile, dbFile + "-wal", dbFile + "-shm"} {
		os.Rename(filepath.Join(f.data, name), filepath.Join(older, name))
	}
	if _, err := ApplyPending(f.data, filepath.Join(f.data, "certs"), filepath.Join(f.data, "covers")); err == nil {
		t.Fatal("a copy that is gone was restored")
	}
	if exists(filepath.Join(f.data, dbFile)) {
		t.Error("an older restore's database was taken back")
	}
	if !LiveMissing(f.data) {
		t.Error("a data folder without its database not reported")
	}
}

// A copy without a secret key, certificates or covers (one made before
// copies held them) restores the database and leaves the live key,
// certificates and covers in place; nothing is left staged.
func TestRestoreKeepsWhatTheCopyLacks(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	certDir, coverDir := filepath.Join(f.data, "certs"), filepath.Join(f.data, "covers")
	if _, err := f.svc.SetDir(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	c, err := f.svc.Snapshot(ctx, Manual)
	if err != nil {
		t.Fatal(err)
	}
	from := filepath.Join(f.svc.Dir(ctx), DatabaseDir, c.Name)
	if err := os.Remove(filepath.Join(from, secretFile)); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{certsDir, coversDir} {
		if err := os.RemoveAll(filepath.Join(from, dir)); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(f.data, secretFile), []byte(liveKey), 0o600)
	os.WriteFile(filepath.Join(certDir, "example.com"), []byte("live cert"), 0o600)
	if err := f.svc.ScheduleRestore(ctx, c.Name, ""); err != nil {
		t.Fatal(err)
	}
	f.conn.Close()
	if _, err := ApplyPending(f.data, certDir, coverDir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(f.data, secretFile)); string(b) != liveKey {
		t.Errorf("secret.key = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(certDir, "example.com")); string(b) != "live cert" {
		t.Errorf("certificate = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(coverDir, "1.jpg")); string(b) != "cover" {
		t.Errorf("cover = %q", b)
	}
	if exists(filepath.Join(f.data, stagingDir)) {
		t.Error("staging folder left behind")
	}
	if !exists(filepath.Join(f.data, dbFile)) {
		t.Error("no database")
	}
}

// A copy made on another computer, whose secret.key does not open here,
// is restored with its backup passphrase.
func TestRestoreOnAnotherComputer(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	certDir, coverDir := filepath.Join(f.data, "certs"), filepath.Join(f.data, "covers")
	if _, err := f.svc.SetDir(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.SetPassphrase(ctx, "too short"); !errors.Is(err, ErrPassphraseTooShort) {
		t.Fatalf("short passphrase: %v", err)
	}
	const passphrase = "correct horse battery staple"
	if err := f.svc.SetPassphrase(ctx, passphrase); err != nil {
		t.Fatal(err)
	}
	if !f.svc.Status(ctx).Passphrase {
		t.Fatal("passphrase not reported")
	}
	c, err := f.svc.Snapshot(ctx, Manual)
	if err != nil {
		t.Fatal(err)
	}
	// Without a passphrase, a later copy cannot leave this computer.
	if err := f.svc.SetPassphrase(ctx, ""); err != nil || f.svc.Status(ctx).Passphrase {
		t.Fatalf("passphrase not removed: %v", err)
	}
	f.now = f.now.AddDate(0, 0, 1) // only the last copy of a day is kept
	plain, err := f.svc.Snapshot(ctx, Manual)
	if err != nil {
		t.Fatal(err)
	}

	// This computer: a key of its own, and the copies' keys sealed for
	// the old one.
	os.WriteFile(filepath.Join(f.data, secretFile), []byte(liveKey), 0o600)
	for _, name := range []string{c.Name, plain.Name} {
		os.WriteFile(filepath.Join(f.svc.Dir(ctx), DatabaseDir, name, secretFile), []byte("sealed elsewhere"), 0o600)
	}
	if err := f.svc.ScheduleRestore(ctx, plain.Name, passphrase); !errors.Is(err, ErrKeyElsewhere) {
		t.Fatalf("copy without a passphrase: %v", err)
	}
	if err := f.svc.ScheduleRestore(ctx, c.Name, ""); !errors.Is(err, ErrPassphraseNeeded) {
		t.Fatalf("no passphrase: %v", err)
	}
	if err := f.svc.ScheduleRestore(ctx, c.Name, "wrong horse battery staple"); !errors.Is(err, ErrPassphraseWrong) {
		t.Fatalf("wrong passphrase: %v", err)
	}
	if f.svc.Status(ctx).RestorePending || exists(filepath.Join(f.data, pendingKeyFile)) {
		t.Fatal("a refused restore is pending")
	}
	if err := f.svc.ScheduleRestore(ctx, c.Name, passphrase); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.CancelPending(); err != nil || exists(filepath.Join(f.data, pendingKeyFile)) {
		t.Fatalf("cancelled restore left its key: %v", err)
	}
	from := filepath.Join(f.svc.Dir(ctx), DatabaseDir, c.Name)
	f.conn.Close()

	// A key that came out damaged is not put in place.
	if err := SchedulePending(ctx, f.data, from, c.Name, passphrase); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(f.data, pendingKeyFile), nil, 0o600)
	if _, err := ApplyPending(f.data, certDir, coverDir); !errors.Is(err, ErrRestoreFailed) {
		t.Fatalf("damaged key restored: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(f.data, secretFile)); string(b) != liveKey {
		t.Fatalf("secret.key = %q after a refused restore", b)
	}

	if err := SchedulePending(ctx, f.data, from, c.Name, passphrase); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyPending(f.data, certDir, coverDir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(f.data, secretFile)); string(b) != testKey {
		t.Errorf("secret.key = %q, want the old computer's key", b)
	}
	if exists(filepath.Join(f.data, pendingKeyFile)) {
		t.Error("the restored key is left beside it")
	}

	// The other computer may still back up to the folder the copy names:
	// backups wait for the admin to choose it again.
	conn, err := db.Open(filepath.Join(f.data, dbFile))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	svc := New(Options{DB: conn, DataDir: f.data, CertDir: certDir})
	held := svc.Status(ctx).Dir
	if held == "" {
		t.Fatal("the copy names no backup folder")
	}
	if err := svc.HoldMovedDir(ctx); err != nil {
		t.Fatal(err)
	}
	if st := svc.Status(ctx); st.Dir != "" || st.HeldDir != held || exists(filepath.Join(f.data, movedFile)) {
		t.Fatalf("after the restore: dir %q, held %q", st.Dir, st.HeldDir)
	}
	if _, err := svc.SetDir(ctx, held); err != nil {
		t.Fatal(err)
	}
	if st := svc.Status(ctx); st.Dir != held || st.HeldDir != "" {
		t.Fatalf("chosen again: dir %q, held %q", st.Dir, st.HeldDir)
	}
}

// A copy a newer hako made is not restored: this one would run on a
// database whose rules it does not know.
func TestRestoreRefusesNewerCopy(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	from := t.TempDir()
	if _, err := f.conn.Exec(`VACUUM INTO ?`, filepath.Join(from, dbFile)); err != nil {
		t.Fatal(err)
	}
	conn, err := db.Open(filepath.Join(from, dbFile))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (999999, 0)`); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if err := SchedulePending(ctx, f.data, from, "x", ""); !errors.Is(err, ErrCopyNewer) {
		t.Fatalf("got %v, want ErrCopyNewer", err)
	}
	if exists(filepath.Join(f.data, pendingFile)) {
		t.Error("a restore was recorded")
	}
}
