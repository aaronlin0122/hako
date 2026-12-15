package backup

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/disk"
	"github.com/aaronlin0122/hako/internal/library"

	"github.com/aaronlin0122/hako/internal/place"
)

// ResourcesDir, under the chosen folder, mirrors the published resources
// (the library's category folders, each in a folder of the same name) when
// the admin asks for it. A file removed from hako
// moves to removedDir/<date> and is deleted after keepRemoved, so a mistake
// is not copied over the only other copy at once.
const (
	ResourcesDir = "resources"
	removedDir   = "resources-removed"
	keepRemoved  = 30 * 24 * time.Hour
	dayLayout    = "2006-01-02"
	// mirrorSpare is room left free on the backup disk after a mirror.
	mirrorSpare = 512 << 20
)

// Settings rows of the mirror.
const (
	mirrorSetting = "backup_resources"
	syncedSetting = "backup_resources_synced"
)

// Errors of the mirror.
var (
	ErrMirrorNoSpace = apperr.New(apperr.Conflict, "backup_resources_no_space")
	ErrMirrorFailed  = apperr.New(apperr.Internal, "backup_resources_failed")
	ErrNoLibrary     = apperr.New(apperr.Conflict, "backup_resources_no_library")
	// ErrLibraryMissing: the library folder is not there (a drive not
	// plugged in). Mirroring then would set every copy aside as removed.
	ErrLibraryMissing = apperr.New(apperr.Conflict, "backup_resources_library_missing")
	// ErrLibraryEmpty: the library holds no resource file at all while the
	// mirror does, as on a new or replaced disk: mirroring then would set
	// every copy aside, and a month later delete it.
	ErrLibraryEmpty = apperr.New(apperr.Conflict, "backup_resources_library_empty")
)

// MirrorStatus is how the resource mirror stands.
type MirrorStatus struct {
	On      bool
	Running bool
	// Synced is when the last mirror finished; zero before the first.
	Synced time.Time
	// Error is why the last mirror failed; nil when it worked.
	Error *apperr.Error
}

func (s *Service) mirrorStatus(ctx context.Context) MirrorStatus {
	s.mu.Lock()
	st := MirrorStatus{Running: s.mirroring, Error: s.mirrorErr}
	s.mu.Unlock()
	var on, synced string
	_ = s.opts.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, mirrorSetting).Scan(&on)
	_ = s.opts.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, syncedSetting).Scan(&synced)
	st.On = on == "1"
	st.Synced, _ = time.Parse(time.RFC3339, synced)
	return st
}

// SetMirror turns the resource mirror on or off. Turning it on starts one
// in the background; turning it off leaves what was copied.
func (s *Service) SetMirror(ctx context.Context, on bool) error {
	if !on {
		_, err := s.opts.DB.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, mirrorSetting)
		return err
	}
	if s.Dir(ctx) == "" {
		return ErrNoDir
	}
	if _, err := s.opts.DB.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, '1')
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, mirrorSetting); err != nil {
		return err
	}
	s.MirrorLater(ctx)
	return nil
}

// MirrorLater asks Run to mirror the resources when the mirror is on and
// none is running. Status says running once it returns.
func (s *Service) MirrorLater(ctx context.Context) {
	if !s.mirrorStatus(ctx).On || !s.claimMirror() {
		return
	}
	s.mirrorAsked <- struct{}{}
}

// logMirror logs a mirror that failed for any reason but ctx ending or
// another mirror being under way.
func logMirror(ctx context.Context, err error) {
	if err != nil && ctx.Err() == nil && !errors.Is(err, ErrBusy) {
		slog.Warn("resource mirror failed", "err", err)
	}
}

// Mirror brings <dir>/resources in line with <library>/files now.
func (s *Service) Mirror(ctx context.Context) error {
	if !s.claimMirror() {
		return ErrBusy
	}
	return s.mirrorClaimed(ctx)
}

// claimMirror marks a mirror as running; false when one already is.
func (s *Service) claimMirror() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mirroring {
		return false
	}
	s.mirroring = true
	return true
}

// mirrorClaimed does the mirror claimMirror let start, and records how it went.
func (s *Service) mirrorClaimed(ctx context.Context) (err error) {
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.mirroring, s.mirrorErr = false, nil
		if err != nil {
			s.mirrorErr = ErrMirrorFailed
			if e, ok := apperr.From(err); ok {
				s.mirrorErr = e
			}
		}
	}()
	dir := s.Dir(ctx)
	if dir == "" {
		return ErrNoDir
	}
	root := s.library(ctx)
	if root == "" {
		return ErrNoLibrary
	}
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		return ErrLibraryMissing
	}
	// The library may have moved around the folder since it was chosen.
	if inResources(root, dir) {
		return ErrDirInFiles
	}
	if !anyFile(root) && anyFile(filepath.Join(dir, ResourcesDir)) {
		return ErrLibraryEmpty
	}
	now := s.opts.Now()
	var copied, removed int
	var bytes int64
	for _, name := range library.ResourceDirs {
		c, b, r, err := mirror(ctx, filepath.Join(root, name), filepath.Join(dir, ResourcesDir, name),
			filepath.Join(dir, removedDir, now.Format(dayLayout), name))
		copied, bytes, removed = copied+c, bytes+b, removed+r
		if err != nil {
			return err
		}
	}
	pruneRemoved(filepath.Join(dir, removedDir), now)
	_, err = s.opts.DB.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, syncedSetting, now.UTC().Format(time.RFC3339))
	slog.Info("resources mirrored", "copied", copied, "bytes", bytes, "set_aside", removed)
	return err
}

// same is true when dst already holds src: the same size and, within the
// two seconds some file systems round to, the same time.
func same(src, dst fs.FileInfo) bool {
	d := src.ModTime().Sub(dst.ModTime())
	return src.Size() == dst.Size() && d < 2*time.Second && d > -2*time.Second
}

// mirror copies what is new or changed in src to dst, then moves files that
// are only in dst to aside. It checks the space first. A file that will not
// copy is left for the next time; the rest still go. It stops when ctx is done.
func mirror(ctx context.Context, src, dst, aside string) (copied int, bytes int64, removed int, err error) {
	// No resources folder at all, while the mirror holds files, is more
	// likely a drive not there than every resource gone.
	if _, err := os.Stat(src); errors.Is(err, fs.ErrNotExist) {
		if held, _ := os.ReadDir(dst); len(held) > 0 {
			return 0, 0, 0, ErrLibraryMissing
		}
	}
	todo, want, need, err := plan(src, dst)
	if err != nil {
		return 0, 0, 0, errors.Join(ErrMirrorFailed, err)
	}
	// Nor is a category with no file left: its copies stay.
	if len(want) == 0 {
		return 0, 0, 0, nil
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return 0, 0, 0, errors.Join(ErrDirUnwritable, err)
	}
	if free, err := disk.Free(dst); err == nil && uint64(need)+mirrorSpare > free {
		return 0, 0, 0, ErrMirrorNoSpace
	}
	var failed error
	for _, f := range todo {
		if err := ctx.Err(); err != nil {
			return copied, bytes, 0, err
		}
		if err := copyInto(ctx, src, dst, aside, f); err != nil {
			if ctx.Err() != nil {
				return copied, bytes, 0, ctx.Err()
			}
			slog.Warn("could not mirror a resource file", "file", f.rel, "err", err)
			failed = cmp.Or(failed, err)
			continue
		}
		copied++
		bytes += f.fi.Size()
	}
	removed, err = moveAside(dst, aside, want)
	if err = errors.Join(failed, err); err != nil {
		return copied, bytes, removed, errors.Join(ErrMirrorFailed, err)
	}
	return copied, bytes, removed, nil
}

// anyFile reports whether a resource category under root holds a file.
func anyFile(root string) bool {
	found := errors.New("found")
	for _, name := range library.ResourceDirs {
		err := filepath.WalkDir(filepath.Join(root, name), func(_ string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && !unfinished(d.Name()) {
				return found
			}
			return nil
		})
		if errors.Is(err, found) {
			return true
		}
	}
	return false
}

// unfinished is a file still being written into the library or the mirror,
// under the name it gets until it is whole.
func unfinished(name string) bool {
	return strings.HasSuffix(name, place.PartSuffix) || strings.HasPrefix(name, ".hako-copy-")
}

// key is how a file of the mirror is known: Windows names ignore case, so a
// file renamed only in case is the same file, not one to set aside.
func key(rel string) string { return strings.ToLower(rel) }

// mirrorFile is a file of src, by its path inside it.
type mirrorFile struct {
	rel string
	fi  fs.FileInfo
}

// plan lists the files of src that dst lacks or holds another version of,
// with the bytes they take, and every file src has.
func plan(src, dst string) (todo []mirrorFile, want map[string]bool, need int64, err error) {
	want = map[string]bool{}
	err = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && p == src {
				return fs.SkipDir
			}
			return err
		}
		if d.IsDir() || unfinished(d.Name()) {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		// A link to a file is kept as the file it points at; anything else
		// that is not a file has nothing to copy.
		if d.Type()&fs.ModeSymlink != 0 {
			if fi, err = os.Stat(p); err != nil || !fi.Mode().IsRegular() {
				slog.Warn("resource mirror skips a link that is not to a file", "path", p, "err", err)
				return nil
			}
		} else if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		want[key(rel)] = true
		if have, err := os.Stat(filepath.Join(dst, rel)); err == nil && same(fi, have) {
			return nil
		}
		todo = append(todo, mirrorFile{rel, fi})
		need += fi.Size()
		return nil
	})
	return todo, want, need, err
}

// copyInto copies f from src to dst through a temporary name, with its
// modified time, so an interrupted copy never looks finished. The copy it
// replaces moves to aside first, as a removed one does: a file damaged or
// overwritten by mistake in the library is not copied over its only other
// copy. A second change the same day keeps the day's first set-aside copy.
func copyInto(ctx context.Context, src, dst, aside string, f mirrorFile) error {
	to := filepath.Join(dst, f.rel)
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(to), ".hako-copy-"+filepath.Base(to))
	err := copyFile(ctx, filepath.Join(src, f.rel), tmp)
	if err == nil {
		err = os.Chtimes(tmp, f.fi.ModTime(), f.fi.ModTime())
	}
	if err == nil {
		err = setAside(to, filepath.Join(aside, f.rel))
	}
	if err == nil {
		err = os.Rename(tmp, to)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// setAside moves the file at p to old, unless there is no file there or
// old is already there.
func setAside(p, old string) error {
	if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() {
		return nil
	}
	if _, err := os.Lstat(old); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		return err
	}
	return os.Rename(p, old)
}

// moveAside moves what hako no longer has from dst to aside, and removes
// the folders that leaves empty and the leftovers of interrupted copies.
func moveAside(dst, aside string, want map[string]bool) (removed int, err error) {
	var dirs []string
	err = filepath.WalkDir(dst, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dst, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if rel != "." {
				dirs = append(dirs, p)
			}
			return nil
		}
		if want[key(rel)] {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".hako-copy-") { // left by an interrupted copy
			return os.Remove(p)
		}
		to := freeName(filepath.Join(aside, rel))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		removed++
		return os.Rename(p, to)
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		os.Remove(dirs[i]) // only empty ones go
	}
	return removed, err
}

// freeName is p, or when something is there already, as when the day set
// a file's earlier version aside, p with a number before its extension:
// both versions are kept.
func freeName(p string) string {
	ext := filepath.Ext(p)
	for n, try := 2, p; ; n++ {
		if _, err := os.Lstat(try); errors.Is(err, fs.ErrNotExist) {
			return try
		}
		try = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(p, ext), n, ext)
	}
}

// pruneRemoved deletes the days set aside more than keepRemoved ago.
func pruneRemoved(root string, now time.Time) {
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		day, err := time.ParseInLocation(dayLayout, e.Name(), now.Location())
		if err != nil || !e.IsDir() || now.Sub(day) <= keepRemoved {
			continue
		}
		if err := os.RemoveAll(filepath.Join(root, e.Name())); err != nil {
			slog.Warn("could not delete old set-aside resources", "dir", e.Name(), "err", err)
		}
	}
}
