package anime

import (
	"context"
	"log/slog"
	"math"
	"os"

	"github.com/aaronlin0122/hako/internal/atomicfile"
	"github.com/aaronlin0122/hako/internal/picture"
)

// smallPosterWidth fits the widest poster tile at twice its size; only the
// work page shows posters larger.
const smallPosterWidth = 400

// SmallPosterFile returns the work's poster scaled down for tiles and
// lists, a fraction of the full one's bytes. It is made from the full
// poster the first time and whenever that changes; a poster that is small
// already, cannot be read or has transparency is returned as it is.
func (s *Service) SmallPosterFile(ctx context.Context, workID int64) (string, error) {
	full, err := s.PosterFile(ctx, workID)
	if err != nil {
		return "", err
	}
	small := s.smallPosterPath(workID)
	fi, err := os.Stat(full)
	if err != nil {
		return "", ErrWorkNotFound
	}
	if si, err := os.Stat(small); err == nil && !si.ModTime().Before(fi.ModTime()) {
		return small, nil
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return "", err
	}
	scaled, ok := picture.Shrink(ctx, data, smallPosterWidth, math.MaxInt)
	if !ok {
		return full, nil
	}
	// On Windows the old small poster cannot be replaced while someone is
	// fetching it; the full one serves until a later request can.
	if err := atomicfile.Write(small, scaled); err != nil {
		slog.Warn("small poster not written", "work", workID, "err", err)
		return full, nil
	}
	return small, nil
}
