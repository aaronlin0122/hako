package resources

import (
	"context"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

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
// cannot be scaled: a WebP, a GIF.
const maxThumbAsIs = 4 << 20

// scalable are the picture names Go reads (package picture).
var scalable = map[string]bool{".jpg": true, ".jpeg": true, ".png": true}

func (s *Service) thumbDir(resourceID int64) string {
	return filepath.Join(s.coverDir, "thumbs", strconv.FormatInt(resourceID, 10))
}

// thumbPath is where a picture's thumbnail is kept: a JPEG, or a PNG for a
// picture with transparency.
func (s *Service) thumbPath(resourceID, fileID int64) string {
	return filepath.Join(s.thumbDir(resourceID), strconv.FormatInt(fileID, 10)+".thumb")
}

// asIsPath marks a picture found not to scale (unreadable, too large, or
// small already), so it is not read again until it changes. Marks from
// before transparent pictures scaled had another name and are passed over.
func (s *Service) asIsPath(resourceID, fileID int64) string {
	return filepath.Join(s.thumbDir(resourceID), strconv.FormatInt(fileID, 10)+".unscaled")
}

// madeFrom says whether path was made from the version of a picture last
// modified at mod: thumbnails and marks carry their picture's time.
func madeFrom(path string, mod time.Time) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.ModTime().Equal(mod)
}

// Thumbnail returns one of r's pictures scaled down for the grid, and its
// content type. It is made the first time and again whenever the picture
// changes, one picture at a time however many ask. A picture that cannot be
// scaled is returned as it is, unless it is too large for a grid. The
// caller has already checked that r may be seen.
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
	thumb, mark := s.thumbPath(r.ID, fileID), s.asIsPath(r.ID, fileID)
	if madeFrom(thumb, fi.ModTime()) {
		return thumb, CoverType(thumb), nil
	}
	if madeFrom(mark, fi.ModTime()) {
		return asIs()
	}

	select {
	case s.thumbing <- struct{}{}:
		defer func() { <-s.thumbing }()
	case <-ctx.Done():
		return "", "", ctx.Err()
	}
	// Another request may have made it while this one waited, or the
	// browser may have gone.
	if madeFrom(thumb, fi.ModTime()) {
		return thumb, CoverType(thumb), nil
	}
	if madeFrom(mark, fi.ModTime()) {
		return asIs()
	}
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return "", "", ErrFileNotFound
	}
	scaled, ok := picture.Shrink(data, thumbWidth, 0)
	out := thumb
	if !ok {
		out = mark
	}
	// Stamped with the time of the picture read, not of now: a picture
	// uploaded again meanwhile is newer, and is scaled again.
	if err := atomicfile.WriteStamped(out, scaled, fi.ModTime()); err != nil {
		slog.Warn("thumbnail not written", "resource", r.ID, "file", fileID, "err", err)
	}
	if !ok {
		return asIs()
	}
	return thumb, CoverType(thumb), nil
}
