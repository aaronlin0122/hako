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
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
)

// Restoring a copy replaces the open database, so it happens at the next
// start, before the database is opened: the running hako only records which
// copy to restore and restarts.

// Errors a person can act on.
var (
	ErrNoSuchCopy     = apperr.New(apperr.NotFound, "backup_no_such_copy")
	ErrRestoreFailed  = apperr.New(apperr.Internal, "backup_restore_failed")
	ErrRestorePending = apperr.New(apperr.Conflict, "backup_restore_pending")
)

// pendingFile, in the data folder, names the copy to restore at the next
// start.
const pendingFile = "restore-pending.json"

// restoredSetting records the last restore, for the admin to see.
const restoredSetting = "backup_restored"

// asidePrefix names the folder, under the data folder, that keeps the files
// a restore replaced; when it happened follows.
const asidePrefix = "before-restore-"

type pending struct {
	// From is the copy's folder.
	From string    `json:"from"`
	Name string    `json:"name"`
	At   time.Time `json:"at"`
}

// Restored is the last restore: which copy, and when it was put in place.
type Restored struct {
	Name string    `json:"name"`
	At   time.Time `json:"at"`
	// Aside is the folder that keeps the files it replaced.
	Aside string `json:"aside"`
}

// ScheduleRestore checks the copy named name and records it to be put in
// place at the next start. The caller then restarts hako.
func (s *Service) ScheduleRestore(ctx context.Context, name string) error {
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
	return SchedulePending(ctx, s.opts.DataDir, from, name)
}

// SchedulePending checks the copy in from and records it to be put in place
// when ApplyPending next runs for dataDir.
func SchedulePending(ctx context.Context, dataDir, from, name string) error {
	if _, err := os.Stat(filepath.Join(dataDir, pendingFile)); err == nil {
		return ErrRestorePending
	}
	if err := check(ctx, filepath.Join(from, dbFile)); err != nil {
		return errors.Join(ErrCheckFailed, err)
	}
	data, err := json.Marshal(pending{From: from, Name: name, At: time.Now()})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dataDir, pendingFile), data, 0o600)
}

// CancelPending forgets a restore that was recorded but has not happened.
func (s *Service) CancelPending() error {
	err := os.Remove(filepath.Join(s.opts.DataDir, pendingFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// ApplyPending puts the recorded copy in place of the database, the secret
// key and the certificates, which are moved aside first. It runs before the
// database is opened. It returns nil, nil when nothing was recorded. When
// it fails, the files are put back as they were.
func ApplyPending(dataDir, certDir string) (*Restored, error) {
	path := filepath.Join(dataDir, pendingFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Tried once: a copy that cannot be restored is not tried at every start.
	if err := os.Remove(path); err != nil {
		return nil, err
	}
	var p pending
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, errors.Join(ErrRestoreFailed, err)
	}

	now := time.Now()
	aside := filepath.Join(dataDir, asidePrefix+now.Format(nameLayout))
	if err := os.MkdirAll(aside, 0o700); err != nil {
		return nil, errors.Join(ErrRestoreFailed, err)
	}
	// What a restore replaces: the database with its journal, the key and
	// the certificates.
	type item struct{ live, kept string }
	var items []item
	for _, name := range []string{dbFile, dbFile + "-wal", dbFile + "-shm", secretFile} {
		items = append(items, item{filepath.Join(dataDir, name), filepath.Join(aside, name)})
	}
	items = append(items, item{certDir, filepath.Join(aside, certsDir)})

	var moved []item
	putBack := func() {
		for _, it := range moved {
			_ = os.RemoveAll(it.live)
			if err := os.Rename(it.kept, it.live); err != nil {
				slog.Error("restore: could not put a file back", "file", it.live, "kept", it.kept, "err", err)
			}
		}
	}
	for _, it := range items {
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

	err = copyFile(filepath.Join(p.From, dbFile), filepath.Join(dataDir, dbFile))
	if err == nil {
		err = copyFile(filepath.Join(p.From, secretFile), filepath.Join(dataDir, secretFile))
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	}
	if err == nil {
		err = copyTree(filepath.Join(p.From, certsDir), certDir)
	}
	if err != nil {
		for _, name := range []string{dbFile, secretFile} {
			_ = os.Remove(filepath.Join(dataDir, name))
		}
		_ = os.RemoveAll(certDir)
		putBack()
		return nil, errors.Join(ErrRestoreFailed, err)
	}
	slog.Info("backup restored", "copy", p.From, "replaced files kept in", aside)
	return &Restored{Name: p.Name, At: now, Aside: aside}, nil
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
