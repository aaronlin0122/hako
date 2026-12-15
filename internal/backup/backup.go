// Package backup keeps copies of hako's database in a folder the admin
// chooses: one a day, early in the morning, and one before each update.
// A copy is a consistent snapshot made while hako runs (SQLite's VACUUM
// INTO), checked with an integrity check before it counts, together with
// the key that opens the database's sealed secrets and the HTTPS
// certificates. Older copies thin out: the last of each of the latest 7
// days, 4 weeks and 6 months stay.
package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // the snapshot is opened on its own to be checked

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/disk"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/lockdown"
	"github.com/aaronlin0122/hako/internal/secret"
)

// Kinds of backup, by what made them.
const (
	Daily  = "daily"
	Manual = "manual"
	Update = "update" // before an update is installed
)

// DatabaseDir is the folder under the chosen one that holds the copies.
const DatabaseDir = "database"

// The files of a copy.
const (
	dbFile     = "hako.db"
	secretFile = "secret.key"
	certsDir   = "certs"
	coversDir  = "covers"
)

// tree is a folder of hako's data that a copy holds beside the database.
type tree struct {
	live  string   // where hako keeps it
	name  string   // its name in a copy
	leave []string // folders in it a copy leaves out
}

// trees are the folders a copy holds: the HTTPS certificates, and the
// resource covers people uploaded, which nothing else could bring back.
// The thumbnails beside them are made again when looked at, and can number
// one per picture in every resource.
func trees(certDir, coverDir string) []tree {
	return []tree{{live: certDir, name: certsDir}, {live: coverDir, name: coversDir, leave: []string{"thumbs"}}}
}

// Errors a person can act on.
var (
	ErrDirNotAbsolute = apperr.New(apperr.Invalid, "backup_dir_not_absolute")
	ErrDirUnwritable  = apperr.New(apperr.Invalid, "backup_dir_unwritable")
	ErrDirInData      = apperr.New(apperr.Invalid, "backup_dir_in_data")
	// ErrDirInFiles: the resources would be copied into themselves, and the
	// copies, with the secret key, listed among the files.
	ErrDirInFiles  = apperr.New(apperr.Invalid, "backup_dir_in_files")
	ErrNoDir       = apperr.New(apperr.Conflict, "backup_no_dir")
	ErrBusy        = apperr.New(apperr.Conflict, "backup_busy")
	ErrFailed      = apperr.New(apperr.Internal, "backup_failed")
	ErrCheckFailed = apperr.New(apperr.Internal, "backup_check_failed")
	// The live database fails the same check, so every copy will: trying
	// again cannot help, an older copy can.
	ErrDatabaseDamaged = apperr.New(apperr.Internal, "backup_database_damaged")
)

const dirSetting = "backup_dir"

// heldDirSetting keeps the backup folder of a copy restored from another
// computer, until the admin chooses a folder again.
const heldDirSetting = "backup_dir_held"

// The daily copy is made at this hour, local time; one is made soon after
// start when the last is older than a day (the PC was off).
const (
	dailyHour  = 4
	catchUpIn  = 5 * time.Minute
	keepDays   = 7
	keepWeeks  = 4
	keepMonths = 6
	// Copies made before an update are kept this long whatever the rules
	// above say: they hold the database as it was before its migrations.
	keepUpdates = 30 * 24 * time.Hour
	// Every copy this new is kept, however many a day.
	keepRecent = 48 * time.Hour
)

// Copy is one backup.
type Copy struct {
	Name string
	Kind string
	At   time.Time
	Size int64
}

// Status is what the admin sees.
type Status struct {
	// Dir is the chosen folder; empty when backups are off.
	Dir string
	// HeldDir, while backups are off after a restore of a copy made on
	// another computer, is the folder they went to there, to choose again.
	HeldDir string
	Copies  []Copy // newest first
	// Running is true while a copy is being made.
	Running bool
	// LastError is why the last attempt failed; nil when it worked.
	LastError *apperr.Error
	LastTry   time.Time
	// SameDisk is true when Dir is on the same physical disk as hako's
	// data or the library: a broken disk would take both.
	SameDisk bool
	// Free is the space left where Dir is; LowSpace is true when it may
	// not hold the next copy.
	Free     uint64
	LowSpace bool
	// Restored is the last restore, if any; RestoreError is why the one
	// tried at this start failed. RestorePending is true while a restore
	// waits for the next start.
	Restored       *Restored
	RestoreError   *apperr.Error
	RestorePending bool
	// Resources is the mirror of the resource files.
	Resources MirrorStatus
	// Passphrase is true when a backup passphrase is set: the copies made
	// since can be restored on another computer.
	Passphrase bool
}

// Options configure a Service.
type Options struct {
	DB *sql.DB
	// DataDir holds secret.key; CertDir the HTTPS certificates; CoverDir
	// the resource covers.
	DataDir, CertDir, CoverDir string
	// Library returns the library root, for the same-disk warning; empty
	// when none is set.
	Library func(ctx context.Context) string
	// Box seals the secret key with the backup passphrase.
	Box *secret.Box
	Now func() time.Time
}

// Service makes and lists backups.
type Service struct {
	opts Options

	mu      sync.Mutex
	running bool
	lastErr *apperr.Error
	lastTry time.Time
	// restoreErr is why the restore tried at this start failed.
	restoreErr *apperr.Error
	// mirroring is true while the resources are mirrored; mirrorErr is why
	// the last mirror failed.
	mirroring bool
	mirrorErr *apperr.Error
	// mirrorAsked carries a mirror MirrorLater claimed to Run, which does it.
	mirrorAsked chan struct{}
	// localCopied is true once localCopy made its copy at this start.
	localCopied bool
}

// New returns a Service. It makes nothing until Run or Snapshot.
func New(opts Options) *Service {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Service{opts: opts, mirrorAsked: make(chan struct{}, 1)}
}

// Dir returns the chosen folder, or "" when backups are off.
func (s *Service) Dir(ctx context.Context) string {
	var dir string
	_ = s.opts.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, dirSetting).Scan(&dir)
	return dir
}

// SetDir chooses the folder backups go to, after checking hako can write
// there; an empty dir turns backups off. Copies already made stay.
func (s *Service) SetDir(ctx context.Context, dir string) (Status, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		_, err := s.opts.DB.ExecContext(ctx, `DELETE FROM settings WHERE key IN (?, ?)`, dirSetting, heldDirSetting)
		if err != nil {
			return Status{}, err
		}
		return s.Status(ctx), nil
	}
	if !filepath.IsAbs(dir) {
		return Status{}, ErrDirNotAbsolute
	}
	dir = filepath.Clean(dir)
	if library.Within(s.opts.DataDir, dir) {
		return Status{}, ErrDirInData
	}
	if inResources(s.library(ctx), dir) {
		return Status{}, ErrDirInFiles
	}
	if err := checkWritable(filepath.Join(dir, DatabaseDir)); err != nil {
		return Status{}, errors.Join(ErrDirUnwritable, err)
	}
	_, err := s.opts.DB.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
		dirSetting, dir)
	if err == nil {
		_, err = s.opts.DB.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, heldDirSetting)
	}
	if err != nil {
		return Status{}, err
	}
	return s.Status(ctx), nil
}

func checkWritable(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".write-test-*")
	if err != nil {
		return err
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

// Status reports the folder, its copies and how the last attempt went.
func (s *Service) Status(ctx context.Context) Status {
	s.mu.Lock()
	st := Status{Running: s.running, LastError: s.lastErr, LastTry: s.lastTry, RestoreError: s.restoreErr}
	s.mu.Unlock()
	st.Restored = s.restored(ctx)
	_, err := os.Stat(filepath.Join(s.opts.DataDir, pendingFile))
	st.RestorePending = err == nil
	st.Passphrase = s.hasPassphrase(ctx)
	st.Dir = s.Dir(ctx)
	if st.Dir == "" {
		_ = s.opts.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, heldDirSetting).Scan(&st.HeldDir)
		return st
	}
	st.Resources = s.mirrorStatus(ctx)
	st.Copies, _ = list(filepath.Join(st.Dir, DatabaseDir))
	if free, err := disk.Free(st.Dir); err == nil {
		st.Free = free
		if len(st.Copies) > 0 {
			st.LowSpace = free < uint64(st.Copies[0].Size)*2
		}
	}
	for _, other := range []string{s.opts.DataDir, s.library(ctx)} {
		if other == "" {
			continue
		}
		if same, err := disk.SameDisk(st.Dir, other); err == nil && same {
			st.SameDisk = true
		}
	}
	return st
}

// inResources reports whether dir is inside one of the resource folders of
// the library at root ("" when there is none).
func inResources(root, dir string) bool {
	return root != "" && slices.ContainsFunc(library.ResourceDirs, func(name string) bool {
		return library.Within(filepath.Join(root, name), dir)
	})
}

func (s *Service) library(ctx context.Context) string {
	if s.opts.Library == nil {
		return ""
	}
	return s.opts.Library(ctx)
}

// Run makes the daily copy at dailyHour, and one soon after start when the
// last is more than a day old, until ctx ends. It also does the mirrors
// MirrorLater asks for, and waits for them before it returns.
func (s *Service) Run(ctx context.Context) {
	var mirrors sync.WaitGroup
	defer mirrors.Wait()
	wait := s.untilNext()
	if s.overdue(ctx) {
		wait = catchUpIn
	}
	next := time.NewTimer(wait)
	defer next.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.mirrorAsked:
			mirrors.Go(func() { logMirror(ctx, s.mirrorClaimed(ctx)) })
			continue
		case <-next.C:
		}
		if s.Dir(ctx) != "" {
			if _, err := s.Snapshot(ctx, Daily); err != nil && ctx.Err() == nil {
				slog.Warn("daily backup failed", "err", err)
			}
			if s.mirrorStatus(ctx).On {
				logMirror(ctx, s.Mirror(ctx))
			}
		}
		next.Reset(s.untilNext())
	}
}

func (s *Service) overdue(ctx context.Context) bool {
	dir := s.Dir(ctx)
	if dir == "" {
		return false
	}
	copies, _ := list(filepath.Join(dir, DatabaseDir))
	return len(copies) == 0 || s.opts.Now().Sub(copies[0].At) > 24*time.Hour
}

func (s *Service) untilNext() time.Duration {
	now := s.opts.Now()
	next := time.Date(now.Year(), now.Month(), now.Day(), dailyHour, 0, 0, 0, now.Location())
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next.Sub(now)
}

// Snapshot makes a copy now, checks it and thins out the older ones. With
// no folder chosen it returns ErrNoDir. While another copy is being made it
// returns ErrBusy, except that an update copy waits for it: the update
// would otherwise fail because of the daily copy.
func (s *Service) Snapshot(ctx context.Context, kind string) (c Copy, err error) {
	dir := s.Dir(ctx)
	if dir == "" {
		return Copy{}, ErrNoDir
	}
	s.mu.Lock()
	for s.running {
		s.mu.Unlock()
		if kind != Update {
			return Copy{}, ErrBusy
		}
		select {
		case <-ctx.Done():
			return Copy{}, ctx.Err()
		case <-time.After(busyPoll):
		}
		s.mu.Lock()
	}
	s.running = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.running, s.lastTry, s.lastErr = false, s.opts.Now(), nil
		if err != nil {
			s.lastErr = ErrFailed
			if e, ok := apperr.From(err); ok {
				s.lastErr = e
			}
		}
	}()

	root := filepath.Join(dir, DatabaseDir)
	// The copies hold what the data folder does, so they are kept as
	// privately; not on a share, whose computer may not know the
	// accounts named, nor on a drive without permissions (FAT32, exFAT).
	if !strings.HasPrefix(root, `\\`) {
		if _, err := lockdown.Folder(root); errors.Is(err, lockdown.ErrForeign) {
			return Copy{}, errors.Join(ErrDirUnwritable, err)
		} else if err != nil {
			slog.Debug("backup folder not made private", "dir", root, "err", err)
		}
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return Copy{}, errors.Join(ErrDirUnwritable, err)
	}
	removeUnfinished(root)
	at := s.opts.Now()
	name := at.Format(nameLayout) + "-" + kind
	// Names count seconds: a second copy within one takes the next free one.
	for exists(filepath.Join(root, name)) {
		at = at.Add(time.Second)
		name = at.Format(nameLayout) + "-" + kind
	}
	tmp := filepath.Join(root, ".tmp-"+name)
	defer os.RemoveAll(tmp) // gone once renamed
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return Copy{}, errors.Join(ErrDirUnwritable, err)
	}
	if _, err := s.opts.DB.ExecContext(ctx, `VACUUM INTO ?`, filepath.Join(tmp, dbFile)); err != nil {
		return Copy{}, errors.Join(ErrFailed, err)
	}
	if err := check(ctx, filepath.Join(tmp, dbFile)); err != nil {
		// Only a check that ran and found damage says so: a request gone
		// meanwhile stops it with an error of its own.
		if live := integrity(ctx, s.opts.DB); errors.Is(live, errDamaged) {
			return Copy{}, errors.Join(ErrDatabaseDamaged, err)
		}
		return Copy{}, errors.Join(ErrCheckFailed, err)
	}
	if err := copyFile(ctx, filepath.Join(s.opts.DataDir, secretFile), filepath.Join(tmp, secretFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Copy{}, errors.Join(ErrFailed, err)
	}
	for _, t := range trees(s.opts.CertDir, s.opts.CoverDir) {
		if err := copyTree(ctx, t.live, filepath.Join(tmp, t.name), t.leave...); err != nil {
			return Copy{}, errors.Join(ErrFailed, err)
		}
	}
	if err := os.Rename(tmp, filepath.Join(root, name)); err != nil {
		return Copy{}, errors.Join(ErrFailed, err)
	}
	c = Copy{Name: name, Kind: kind, At: at, Size: size(filepath.Join(root, name))}
	slog.Info("backup made", "name", name, "bytes", c.Size)
	s.prune(root)
	return c, nil
}

// busyPoll is how often an update copy looks whether the copy in its way
// is done.
const busyPoll = time.Second

// recentUpdate is how new an update copy must be to count as the one made
// for the update being started.
const recentUpdate = 30 * time.Minute

// BeforeUpdate makes an update copy for a new hako about to change the
// database, unless the update from the site made one moments ago. With no
// folder chosen, or none it can write to, it keeps the one copy in the data
// folder instead. An update by double-click makes none of its own: this is
// the one.
func (s *Service) BeforeUpdate(ctx context.Context) error {
	dir := s.Dir(ctx)
	if dir == "" {
		return s.localCopy(ctx)
	}
	copies, _ := list(filepath.Join(dir, DatabaseDir))
	if len(copies) > 0 && copies[0].Kind == Update && s.opts.Now().Sub(copies[0].At) < recentUpdate {
		return nil
	}
	if _, err := s.Snapshot(ctx, Update); err != nil {
		// The backup drive unplugged, say: the change still goes ahead,
		// but not with nothing to go back to.
		return errors.Join(err, s.localCopy(ctx))
	}
	return nil
}

// localCopyFile, in the data folder, is the database as it was before the
// last change hako made to it with no backup folder to copy it to; each
// start that makes such changes replaces it, once: a second change in the
// same start, arranging the library after migrating, would otherwise copy
// the migrated database over the one from before.
const localCopyFile = "hako-before-update.db"

// localCopy writes localCopyFile.
func (s *Service) localCopy(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.localCopied {
		return nil
	}
	dst := filepath.Join(s.opts.DataDir, localCopyFile)
	tmp := dst + ".tmp"
	_ = os.Remove(tmp)
	defer os.Remove(tmp) // gone once renamed
	if _, err := s.opts.DB.ExecContext(ctx, `VACUUM INTO ?`, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return err
	}
	s.localCopied = true
	return nil
}

// removeUnfinished removes what earlier snapshots left half made, when
// hako stopped before they were done. Only one snapshot runs at a time, so
// none of these is still being written.
func removeUnfinished(root string) {
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".tmp-") {
			if err := os.RemoveAll(filepath.Join(root, e.Name())); err != nil {
				slog.Warn("unfinished backup not removed", "name", e.Name(), "err", err)
			}
		}
	}
}

// check opens a copy read-only and runs SQLite's integrity check on it.
func check(ctx context.Context, path string) error {
	conn, err := sql.Open("sqlite", db.URI(path, url.Values{"mode": {"ro"}}))
	if err != nil {
		return err
	}
	defer conn.Close()
	return integrity(ctx, conn)
}

// newer reports whether the copy at path was made by a newer hako, whose
// database this one would run without knowing its rules.
func newer(path string) (bool, error) {
	conn, err := sql.Open("sqlite", db.URI(path, url.Values{"mode": {"ro"}}))
	if err != nil {
		return false, err
	}
	defer conn.Close()
	return db.Ahead(conn)
}

// errDamaged is a database that SQLite's integrity check found wrong.
var errDamaged = errors.New("integrity check failed")

// integrity runs SQLite's integrity check on a database: errDamaged when it
// finds something wrong, another error when it cannot run.
func integrity(ctx context.Context, conn *sql.DB) error {
	var result string
	if err := conn.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("%w: %s", errDamaged, result)
	}
	return nil
}

// prune removes the copies the keep rules no longer want, never the one a
// restore waits for.
func (s *Service) prune(root string) {
	copies, err := list(root)
	if err != nil {
		return
	}
	keep := keepSet(copies, s.opts.Now())
	// Not while a restore is being recorded: its copy, checked first for
	// minutes perhaps, is not yet named in the record.
	scheduling.Lock()
	defer scheduling.Unlock()
	if data, err := os.ReadFile(filepath.Join(s.opts.DataDir, pendingFile)); err == nil {
		var p pending
		if json.Unmarshal(data, &p) == nil {
			keep[filepath.Base(p.From)] = true
		}
	}
	for _, c := range copies {
		if !keep[c.Name] {
			if err := os.RemoveAll(filepath.Join(root, c.Name)); err != nil {
				slog.Warn("old backup not removed", "name", c.Name, "err", err)
			}
			sizes.Delete(filepath.Join(root, c.Name))
		}
	}
}

// keepSet picks, from copies newest first, every copy of the last
// keepRecent, the last copy of each of the latest keepDays days, keepWeeks
// weeks and keepMonths months, and every copy made before an update within
// keepUpdates. A copy made later the same day does not take the place of
// the morning's, which may be the one wanted back; nor, with the clock set
// back, is the copy just made the oldest and gone at once.
func keepSet(copies []Copy, now time.Time) map[string]bool {
	keep := map[string]bool{}
	for _, c := range copies {
		if now.Sub(c.At) < keepRecent {
			keep[c.Name] = true
		}
	}
	pick := func(limit int, period func(time.Time) string) {
		seen := map[string]bool{}
		for _, c := range copies {
			p := period(c.At)
			if seen[p] {
				continue
			}
			if len(seen) == limit {
				return
			}
			seen[p] = true
			keep[c.Name] = true
		}
	}
	pick(keepDays, func(t time.Time) string { return t.Format("2006-01-02") })
	pick(keepWeeks, func(t time.Time) string { y, w := t.ISOWeek(); return fmt.Sprint(y, w) })
	pick(keepMonths, func(t time.Time) string { return t.Format("2006-01") })
	for _, c := range copies {
		if c.Kind == Update && now.Sub(c.At) < keepUpdates {
			keep[c.Name] = true
		}
	}
	return keep
}

const nameLayout = "2006-01-02_150405"

var nameRE = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}_\d{6})-(daily|manual|update)$`)

// list returns the copies in root, newest first. Folders it did not make
// are left out.
func list(root string) ([]Copy, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var copies []Copy
	for _, e := range entries {
		m := nameRE.FindStringSubmatch(e.Name())
		if !e.IsDir() || m == nil {
			continue
		}
		at, err := time.ParseInLocation(nameLayout, m[1], time.Local)
		if err != nil {
			continue
		}
		copies = append(copies, Copy{Name: e.Name(), Kind: m[2], At: at, Size: copySize(filepath.Join(root, e.Name()))})
	}
	sort.Slice(copies, func(i, j int) bool { return copies[i].At.After(copies[j].At) })
	return copies, nil
}

// sizes holds each copy's size once counted: a copy does not change once
// in place, and counting it reads every file in it, which the admin pages
// would otherwise do for every copy whenever they look.
var sizes sync.Map // full path of a copy → int64

func copySize(dir string) int64 {
	if n, ok := sizes.Load(dir); ok {
		return n.(int64)
	}
	n := size(dir)
	sizes.Store(dir, n)
	return n
}

func size(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}
