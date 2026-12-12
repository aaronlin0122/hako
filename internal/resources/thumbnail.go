package resources

import (
	"context"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/aaronlin0122/hako/internal/atomicfile"
	"github.com/aaronlin0122/hako/internal/picture"
)

// thumbWidth fits a cell of the picture grid at twice its size.
const thumbWidth = 360

// thumbsAtOnce is how many pictures are scaled at the same time: opening a
// grid of an art book asks for dozens.
const thumbsAtOnce = 2

// maxThumbSource is the largest picture read to scale for the grid.
const maxThumbSource = 50 << 20

// maxThumbAsIs is the largest picture the grid shows as it is when it
// cannot be scaled: a WebP, a GIF, a transparent PNG.
const maxThumbAsIs = 4 << 20

// scalable are the picture names Go reads (package picture).
var scalable = map[string]bool{".jpg": true, ".jpeg": true, ".png": true}

func (s *Service) thumbDir(resourceID int64) string {
	return filepath.Join(s.coverDir, "thumbs", strconv.FormatInt(resourceID, 10))
}

func (s *Service) thumbPath(resourceID, fileID int64) string {
	return filepath.Join(s.thumbDir(resourceID), strconv.FormatInt(fileID, 10)+".jpg")
}

// Thumbnail returns one of r's pictures scaled down for the grid, and its
// content type. It is made the first time and again whenever the picture
// changes. A picture that cannot be scaled is returned as it is, unless it
// is too large for a grid. The caller has already checked that r may be seen.
func (s *Service) Thumbnail(ctx context.Context, r *Resource, fileID int64) (string, string, error) {
	src, f, err := s.FilePath(ctx, r, fileID)
	if err != nil {
		return "", "", err
	}
	preview, typ := PreviewOf(f.Name)
	if preview != PreviewImage {
		return "", "", ErrFileNotFound
	}
	fi, err := os.Stat(src)
	if err != nil {
		return "", "", ErrFileNotFound
	}
	asIs := func() (string, string, error) {
		if fi.Size() > maxThumbAsIs {
			return "", "", ErrFileNotFound
		}
		return src, typ, nil
	}
	if !scalable[strings.ToLower(path.Ext(f.Name))] || fi.Size() > maxThumbSource {
		return asIs()
	}
	thumb := s.thumbPath(r.ID, fileID)
	if ti, err := os.Stat(thumb); err == nil && !ti.ModTime().Before(fi.ModTime()) {
		return thumb, "image/jpeg", nil
	}

	select {
	case s.thumbing <- struct{}{}:
		defer func() { <-s.thumbing }()
	case <-ctx.Done():
		return "", "", ctx.Err()
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return "", "", ErrFileNotFound
	}
	scaled, ok := picture.Shrink(data, thumbWidth, 0)
	if !ok {
		return asIs()
	}
	err = os.MkdirAll(filepath.Dir(thumb), 0o755)
	if err == nil {
		err = atomicfile.Write(thumb, scaled)
	}
	if err != nil {
		slog.Warn("thumbnail not written", "resource", r.ID, "file", fileID, "err", err)
		return asIs()
	}
	return thumb, "image/jpeg", nil
}
