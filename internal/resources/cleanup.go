package resources

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/library"
)

// How long things are kept before Cleanup deletes them.
const (
	draftTTL    = 2 * 24 * time.Hour
	rejectedTTL = 7 * 24 * time.Hour
	trashTTL    = 30 * 24 * time.Hour
)

// Cleanup deletes drafts nobody added to for two days, uploads rejected a
// week ago, unfinished uploads nobody sent to for a day and trash older than
// 30 days. What cannot go now (a file open in another program, say) is
// left for the next time; the rest still goes.
func (s *Service) Cleanup(ctx context.Context) error {
	now := s.now()
	stale, err := s.query(ctx, `WHERE (r.status = 'draft' AND r.updated_at < ?)
		OR (r.status = 'rejected' AND r.reviewed_at < ?)`, now.Add(-draftTTL).Unix(), now.Add(-rejectedTTL).Unix())
	var errs []error
	if err != nil {
		errs = append(errs, err)
	}
	for i := range stale {
		if err := s.remove(ctx, &stale[i], false); err != nil {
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
	if _, err := s.db.ExecContext(ctx, `DELETE FROM upload_trash WHERE deleted_at <= ?`,
		now.Add(-trashTTL).Unix()); err != nil {
		errs = append(errs, err)
	}
	entries, err := os.ReadDir(abs(root, library.TrashDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		errs = append(errs, err)
	}
	for _, e := range entries {
		// Named <unix time deleted>-<what>, from resources and anime alike.
		stamp, _, _ := strings.Cut(e.Name(), "-")
		at, err := strconv.ParseInt(stamp, 10, 64)
		if err != nil || now.Sub(time.Unix(at, 0)) < trashTTL {
			continue
		}
		if err := os.RemoveAll(abs(root, library.TrashDir+"/"+e.Name())); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// RunCleanup calls Cleanup now and then every hour until ctx ends.
func (s *Service) RunCleanup(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := s.Cleanup(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("resource cleanup", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
