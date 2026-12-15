package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/atomicfile"
	"github.com/aaronlin0122/hako/internal/lockdown"
	"github.com/aaronlin0122/hako/internal/secret"
)

// Restoring a copy replaces the open database, so it happens at the next
// start, before the database is opened: the running hako only records which
// copy to restore and restarts.

// Errors a person can act on.
var (
	ErrNoSuchCopy    = apperr.New(apperr.NotFound, "backup_no_such_copy")
	ErrRestoreFailed = apperr.New(apperr.Internal, "backup_restore_failed")
	// ErrRestartFailed is a restore given up because hako could not restart
	// to do it.
	ErrRestartFailed  = apperr.New(apperr.Internal, "backup_restart_failed")
	ErrRestorePending = apperr.New(apperr.Conflict, "backup_restore_pending")
	// ErrCopyNewer is a copy made by a newer hako than the one running.
	ErrCopyNewer = apperr.New(apperr.Conflict, "backup_copy_newer")
)

// pendingFile, in the data folder, names the copy to restore at the next
// start.
const pendingFile = "restore-pending.json"

// restoredSetting records the last restore, for the admin to see.
const restoredSetting = "backup_restored"

// movedFile, in the data folder, marks a restore of a copy made on another
// computer: its backup folder may be that computer's too, where two hakos
// would each thin out the other's copies. The next start holds the folder
// back until the admin chooses it again (HoldMovedDir).
const movedFile = "restored-from-elsewhere"

// AsidePrefix names the folder, under the data folder, that keeps the files
// a restore replaced; when it happened follows.
const AsidePrefix = "before-restore-"

// stagingDir, in the data folder, holds a copy being restored until all of it is there.
const stagingDir = ".restoring"

type pending struct {
	// From is the copy's folder.
	From string    `json:"from"`
	Name string    `json:"name"`
	At   time.Time `json:"at"`
	// Key is true when the copy's key comes from pendingKeyFile: the
	// copy's own cannot be opened on this computer.
	Key bool `json:"key,omitempty"`
	// Aside is the folder this restore moves the live files to, written
	// before the first moves: a restore cut short takes back from it, and
	// from no other.
	Aside string `json:"aside,omitempty"`
}

// Restored is the last restore: which copy, and when it was put in place.
type Restored struct {
	Name string    `json:"name"`
	At   time.Time `json:"at"`
	// Aside is the folder that keeps the files it replaced.
	Aside string `json:"aside"`
}

// ScheduleRestore checks the copy named name and records it to be put in
// place at the next start. The caller then restarts hako. passphrase is the
// backup passphrase, needed for a copy made on another computer.
func (s *Service) ScheduleRestore(ctx context.Context, name, passphrase string) error {
	dir := s.Dir(ctx)
	if dir == "" {
		return ErrNoDir
	}
	if !nameRE.MatchString(name) {
		return ErrNoSuchCopy
	}
	from := filepath.Join(dir, DatabaseDir, name)
	if _, err := os.Stat(filepath.Join(from, dbFile)); err != nil {
		return ErrNoSuchCopy
	}
	return SchedulePending(ctx, s.opts.DataDir, from, name, passphrase)
}

// SchedulePending checks the copy in from and records it to be put in place
// when ApplyPending next runs for dataDir. A copy whose secret key does not
// open on this computer needs its backup passphrase; its key is then
// written for this computer, to go in place of the copy's.
func SchedulePending(ctx context.Context, dataDir, from, name, passphrase string) error {
	// Two restores asked for at once must not mix one's record with the
	// other's key.
	scheduling.Lock()
	defer scheduling.Unlock()
	if _, err := os.Stat(filepath.Join(dataDir, pendingFile)); err == nil {
		return ErrRestorePending
	}
	if err := check(ctx, filepath.Join(from, dbFile)); err != nil {
		return errors.Join(ErrCheckFailed, err)
	}
	if ahead, err := newer(filepath.Join(from, dbFile)); err != nil {
		return errors.Join(ErrCheckFailed, err)
	} else if ahead {
		return ErrCopyNewer
	}
	key, err := keyFor(ctx, from, passphrase)
	if err != nil {
		return err
	}
	p := pending{From: from, Name: name, At: time.Now(), Key: key != nil}
	if p.Key {
		if err := secret.WriteKey(filepath.Join(dataDir, pendingKeyFile), key); err != nil {
			return err
		}
	}
	data, err := json.Marshal(p)
	if err == nil {
		err = os.WriteFile(filepath.Join(dataDir, pendingFile), data, 0o600)
	}
	if err != nil {
		forgetPending(dataDir)
	}
	return err
}

var scheduling sync.Mutex

// CancelPending forgets a restore that was recorded but has not happened.
// It waits for one being recorded: the record would otherwise arrive after
// its key was taken away.
func (s *Service) CancelPending() error {
	scheduling.Lock()
	defer scheduling.Unlock()
	return forgetPending(s.opts.DataDir)
}

// forgetPending removes the record of a restore and the key it brings.
func forgetPending(dataDir string) error {
	var errs []error
	for _, name := range []string{pendingFile, pendingKeyFile} {
		if err := os.Remove(filepath.Join(dataDir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// ApplyPending puts the recorded copy in place of the database, the secret
// key, the certificates and the covers, which are moved aside first. It runs
// before the database is opened. It returns nil, nil when nothing was
// recorded. When it fails, the files are put back as they were.
func ApplyPending(dataDir, certDir, coverDir string) (*Restored, error) {
	folders := trees(certDir, coverDir)
	path := filepath.Join(dataDir, pendingFile)
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	// Tried once, whatever happens: a copy that cannot be restored is not
	// tried at every start. Only a crash or a power cut before the copy is
	// in place, or live files that could not be put back, leave the record,
	// and the next start does it all again.
	keep := false
	defer func() {
		if keep {
			return
		}
		if err := forgetPending(dataDir); err != nil {
			slog.Error("restore: could not forget the recorded restore", "err", err)
		}
	}()
	// Only hako and an elevated hako restore write the record; one another
	// account left there would bring in a database of its choosing.
	for _, name := range []string{pendingFile, pendingKeyFile} {
		ok, err := lockdown.Trusted(filepath.Join(dataDir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, errors.Join(ErrRestoreFailed, err)
		}
		if !ok {
			return nil, errors.Join(ErrRestoreFailed, fmt.Errorf("%s was written by another account", name))
		}
	}
	// Read once it is known to be the record hako wrote.
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.Join(ErrRestoreFailed, err)
	}
	var p pending
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, errors.Join(ErrRestoreFailed, err)
	}
	// Should this copy not come in, hako must not start on a new, empty
	// database while the live one waits aside.
	if err := takeBack(dataDir, p.Aside, folders); err != nil {
		keep = true
		return nil, errors.Join(ErrRestoreFailed, err)
	}

	// The copy is brought in whole, and on disk, before anything live moves:
	// a crash or a power cut while it copies leaves the database as it was.
	ctx := context.Background()
	stage := filepath.Join(dataDir, stagingDir)
	_ = os.RemoveAll(stage)
	defer os.RemoveAll(stage)
	err = os.MkdirAll(stage, 0o700)
	if err == nil {
		err = copyFile(ctx, filepath.Join(p.From, dbFile), filepath.Join(stage, dbFile))
	}
	if err == nil {
		// A folder of replaced files holds its database's journal, whose
		// last changes the check read and must not be left behind. hako's
		// own copies have none.
		err = copyFile(ctx, filepath.Join(p.From, dbFile+"-wal"), filepath.Join(stage, dbFile+"-wal"))
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	}
	if err == nil {
		key := filepath.Join(p.From, secretFile)
		if p.Key {
			key = filepath.Join(dataDir, pendingKeyFile)
		}
		err = copyFile(ctx, key, filepath.Join(stage, secretFile))
		if errors.Is(err, fs.ErrNotExist) && !p.Key {
			err = nil
		}
	}
	for _, t := range folders {
		if err == nil {
			err = copyTree(ctx, filepath.Join(p.From, t.name), filepath.Join(stage, t.name))
		}
	}
	// A key this computer cannot open would leave a hako that does not
	// start; the copy's own was checked when the restore was asked for.
	if err == nil && exists(filepath.Join(stage, secretFile)) && !secret.KeyOpens(filepath.Join(stage, secretFile)) {
		err = errors.New("the key to restore does not open on this computer")
	}
	if err != nil {
		return nil, errors.Join(ErrRestoreFailed, err)
	}

	now := time.Now()
	aside := filepath.Join(dataDir, AsidePrefix+now.Format(nameLayout))
	if err := os.MkdirAll(aside, 0o700); err != nil {
		return nil, errors.Join(ErrRestoreFailed, err)
	}
	p.Aside = aside
	if data, err = json.Marshal(p); err == nil {
		err = atomicfile.Write(path, data)
	}
	if err != nil {
		return nil, errors.Join(ErrRestoreFailed, err)
	}
	// What a restore replaces: the database with its journal, and the key
	// and each folder where the copy has them (a copy without a key must not
	// cost the secrets sealed with the live one, and one made before copies
	// held covers must not cost the covers).
	// The live journal goes whatever the copy holds: it belongs to the old database.
	type item struct{ live, kept, staged string }
	var items []item
	for _, name := range []string{dbFile, dbFile + "-wal", dbFile + "-shm", secretFile} {
		items = append(items, item{filepath.Join(dataDir, name), filepath.Join(aside, name), filepath.Join(stage, name)})
	}
	for _, t := range folders {
		items = append(items, item{t.live, filepath.Join(aside, t.name), filepath.Join(stage, t.name)})
	}
	journal := func(it item) bool { return strings.HasSuffix(it.live, "-wal") || strings.HasSuffix(it.live, "-shm") }

	var moved, placed []item
	putBack := func() {
		for _, it := range placed {
			_ = os.RemoveAll(it.live)
		}
		for _, it := range moved {
			_ = os.RemoveAll(it.live)
			if err := os.Rename(it.kept, it.live); err != nil {
				slog.Error("restore: could not put a file back", "file", it.live, "kept", it.kept, "err", err)
				keep = true // the next start puts it back first
			}
		}
	}
	for _, it := range items {
		if !journal(it) && !exists(it.staged) {
			continue
		}
		err := os.Rename(it.live, it.kept)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			putBack()
			return nil, errors.Join(ErrRestoreFailed, fmt.Errorf("move aside %s: %w", it.live, err))
		}
		moved = append(moved, it)
	}
	for _, it := range items {
		if !exists(it.staged) {
			continue
		}
		if err := os.Rename(it.staged, it.live); err != nil {
			putBack()
			return nil, errors.Join(ErrRestoreFailed, fmt.Errorf("put in place %s: %w", it.live, err))
		}
		placed = append(placed, it)
	}
	slog.Info("backup restored", "copy", p.From, "replaced files kept in", aside)
	if p.Key {
		if err := atomicfile.Write(filepath.Join(dataDir, movedFile), nil); err != nil {
			slog.Error("restore: backups not held back after a copy from another computer", "err", err)
		}
	}
	return &Restored{Name: p.Name, At: now, Aside: aside}, nil
}

// takeBack undoes a restore cut short, which had recorded aside before
// its first move: everything it moved there goes back to its place, over
// whatever of the copy it had put there. Only then can the restore run
// again from the start, or, failing, leave the files as they were; and the
// folder it names next is the one that keeps the files it replaced.
func takeBack(dataDir, aside string, folders []tree) error {
	if aside == "" {
		return nil
	}
	// What stands in their place is moved aside too, never deleted: should
	// the record have outlived a restore that finished, as when it could
	// not be removed, that is everything since.
	var errs []error
	superseded := aside + "-taken-back"
	for n := 2; exists(superseded); n++ {
		superseded = fmt.Sprintf("%s-taken-back-%d", aside, n)
	}
	back := func(kept, live string) {
		if !exists(kept) {
			return
		}
		if exists(live) {
			if err := os.MkdirAll(superseded, 0o700); err != nil {
				errs = append(errs, err)
				return
			}
			if err := os.Rename(live, filepath.Join(superseded, filepath.Base(kept))); err != nil {
				errs = append(errs, err)
				return
			}
		}
		errs = append(errs, os.Rename(kept, live))
	}
	for _, name := range []string{dbFile, dbFile + "-wal", dbFile + "-shm", secretFile} {
		back(filepath.Join(aside, name), filepath.Join(dataDir, name))
	}
	for _, t := range folders {
		back(filepath.Join(aside, t.name), t.live)
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	slog.Warn("restore: put back the files an unfinished restore moved aside", "from", aside)
	// Empty now; the restore that follows makes its own.
	_ = os.Remove(aside)
	return nil
}

// LiveMissing reports whether the data folder lacks its database or its
// key: after a restore that failed, hako must not start and make new ones
// while the real ones wait in a folder of replaced files.
func LiveMissing(dataDir string) bool {
	return !exists(filepath.Join(dataDir, dbFile)) || !exists(filepath.Join(dataDir, secretFile))
}

// NoteRestored records, in the restored database, that it was restored.
func (s *Service) NoteRestored(ctx context.Context, r *Restored) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = s.opts.DB.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, restoredSetting, string(data))
	return err
}

// HoldMovedDir, after a restore of a copy made on another computer, turns
// backups off and keeps their folder for the admin to choose again, which
// SetDir does: the other computer may still be backing up there.
func (s *Service) HoldMovedDir(ctx context.Context) error {
	marker := filepath.Join(s.opts.DataDir, movedFile)
	if !exists(marker) {
		return nil
	}
	tx, err := s.opts.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO settings (key, value) SELECT ?, value FROM settings WHERE key = ?
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, heldDirSetting, dirSetting); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, dirSetting); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return os.Remove(marker)
}

// NoteRestoreFailed records that the restore tried at this start failed,
// for the admin to see until the next start.
func (s *Service) NoteRestoreFailed(err error) {
	e, ok := apperr.From(err)
	if !ok {
		e = ErrRestoreFailed
	}
	s.mu.Lock()
	s.restoreErr = e
	s.mu.Unlock()
}

func (s *Service) restored(ctx context.Context) *Restored {
	var raw string
	if err := s.opts.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, restoredSetting).
		Scan(&raw); err != nil {
		return nil
	}
	var r Restored
	if json.Unmarshal([]byte(raw), &r) != nil {
		return nil
	}
	return &r
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
