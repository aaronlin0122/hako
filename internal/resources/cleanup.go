package resources

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/place"
)

// How long things are kept before Cleanup deletes them.
const (
	draftTTL    = 2 * 24 * time.Hour
	rejectedTTL = 7 * 24 * time.Hour
	TrashKept   = 30 * 24 * time.Hour
	partTTL     = 24 * time.Hour
)

// Cleanup deletes drafts nobody added to for two days, uploads rejected a
// week ago, unfinished uploads nobody sent to for a day, copies a crash cut
// short and trash older than 30 days. What cannot go now (a file open in another program, say) is
// left for the next time; the rest still goes.
func (s *Service) Cleanup(ctx context.Context) error {
	now := s.now()
	draftBefore, rejectedBefore := now.Add(-draftTTL), now.Add(-rejectedTTL)
	stale, err := s.query(ctx, `WHERE (r.status = 'draft' AND r.updated_at < ?)
		OR (r.status = 'rejected' AND r.reviewed_at < ?)`, draftBefore.Unix(), rejectedBefore.Unix())
	var errs []error
	if err != nil {
		errs = append(errs, err)
	}
	// Each is looked at again as it goes: a draft submitted or added to
	// since the list, or a rejection undone, stays.
	stillStale := func(r *Resource) error {
		if (r.Status == Draft && r.UpdatedAt.Before(draftBefore)) ||
			(r.Status == Rejected && r.ReviewedAt != nil && r.ReviewedAt.Before(rejectedBefore)) {
			return nil
		}
		return errChanged
	}
	for _, r := range stale {
		if err := s.remove(ctx, r.ID, false, stillStale); err != nil && !errors.Is(err, errChanged) && !errors.Is(err, ErrNotFound) {
			errs = append(errs, err)
		}
	}

	root, err := s.root(ctx)
	if errors.Is(err, library.ErrNotSet) {
		return errors.Join(errs...)
	}
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	if err := s.cleanUploads(ctx, root); err != nil {
		errs = append(errs, err)
	}
	// Stamped as the trash entries are, so they go together.
	for _, table := range []string{"upload_trash", "trashed"} {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE deleted_at <= ?`,
			now.Add(-TrashKept).Unix()); err != nil {
			errs = append(errs, err)
		}
	}
	entries, err := os.ReadDir(abs(root, library.TrashDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		errs = append(errs, err)
	}
	for _, e := range entries {
		// Named <unix time deleted>-<what>, from resources and anime alike.
		stamp, _, _ := strings.Cut(e.Name(), "-")
		at, err := strconv.ParseInt(stamp, 10, 64)
		if err != nil || now.Sub(time.Unix(at, 0)) < TrashKept {
			continue
		}
		if err := os.RemoveAll(abs(root, library.TrashDir+"/"+e.Name())); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// removeParts deletes copies a crash cut short anywhere in the library:
// files ending in place.PartSuffix not written to for a day.
func removeParts(root string, now time.Time) error {
	var errs []error
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // a folder that cannot be read keeps what it holds
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(d.Name(), place.PartSuffix) {
			return nil
		}
		if info, err := d.Info(); err == nil && now.Sub(info.ModTime()) > partTTL {
			if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, err)
			}
		}
		return nil
	})
	return errors.Join(append(errs, err)...)
}

// RunCleanup calls Cleanup now and then every hour until ctx ends. Copies
// cut short are looked for at start and a day later, and not again: that
// walks the whole library, millions of files on disks that would rather
// sleep. A copy that fails while hako runs deletes its own part, so only a
// run that died leaves one, and the walk a day after start finds the last
// such run's parts old enough to go.
func (s *Service) RunCleanup(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for hour := 0; ; hour++ {
		if err := s.Cleanup(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("resource cleanup", "err", err)
		}
		if hour == 0 || hour == 24 {
			if root, err := s.root(ctx); err == nil {
				if err := removeParts(root, s.now()); err != nil && ctx.Err() == nil {
					slog.Warn("resource cleanup: cut-short copies", "err", err)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
