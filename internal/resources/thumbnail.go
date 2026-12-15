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

// Size is a picture's scaled size: Thumb for the grid, Screen for the
// viewer.
type Size struct {
	width int
	// name ends a scaled copy's file, mark ends that of its mark.
	name, mark string
	// maxAsIs is the largest picture shown as it is when it cannot be
	// scaled; 0 for any.
	maxAsIs int64
	// maxBytes is the largest picture no wider than width shown as it is
	// rather than made again smaller.
	maxBytes int
}

var (
	// Thumb fits a cell of the picture grid at twice its size. A WebP or a
	// GIF over 4 MB is not shown in the grid.
	Thumb = Size{width: 360, name: ".thumb", mark: ".unscaled", maxAsIs: 4 << 20}
	// Screen is enough for a screen, sharp on a phone's: an art book's scan
	// of 50 megapixels, and the next one loading, would outgrow what Safari
	// lets a page hold. The viewer zooms into the picture as it is.
	Screen = Size{width: 2560, name: ".screen", mark: ".screen-unscaled", maxBytes: 4 << 20}
)

var sizes = []Size{Thumb, Screen}

// thumbsAtOnce is how many pictures are scaled at the same time: opening a
// grid of an art book asks for dozens.
const thumbsAtOnce = 2

// maxThumbSource is the largest picture read to scale for the grid.
const maxThumbSource = 50 << 20

// scalable are the picture names Go reads (package picture).
var scalable = map[string]bool{".jpg": true, ".jpeg": true, ".png": true}

func (s *Service) thumbDir(resourceID int64) string {
	return filepath.Join(s.coverDir, "thumbs", strconv.FormatInt(resourceID, 10))
}

// thumbPath is where a picture scaled to size is kept: a JPEG, or a PNG
// for a picture with transparency.
func (s *Service) thumbPath(resourceID, fileID int64, size Size) string {
	return filepath.Join(s.thumbDir(resourceID), strconv.FormatInt(fileID, 10)+size.name)
}

// asIsPath marks a picture found not to scale to size (unreadable, too
// large, or small already), so it is not read again until it changes.
// Marks from before transparent pictures scaled had another name and are
// passed over.
func (s *Service) asIsPath(resourceID, fileID int64, size Size) string {
	return filepath.Join(s.thumbDir(resourceID), strconv.FormatInt(fileID, 10)+size.mark)
}

// madeFrom says whether path was made from the version of a picture last
// modified at mod: thumbnails and marks carry their picture's time.
func madeFrom(path string, mod time.Time) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.ModTime().Equal(mod)
}

// huge reports whether the picture at p claims a size that would take a
// browser showing it down: not sent as its own thumbnail or for the screen.
func huge(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	return picture.Huge(f)
}

// Scaled returns one of r's pictures scaled down to size, and its content
// type. It is made the first time and again whenever the picture changes,
// a few pictures at a time however many ask. A picture that cannot be
// scaled is returned as it is, unless it is too large for size. The caller
// has already checked that r may be seen.
func (s *Service) Scaled(ctx context.Context, r *Resource, fileID int64, size Size) (string, string, error) {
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
		if size.maxAsIs > 0 && fi.Size() > size.maxAsIs || huge(src) {
			return "", "", ErrFileNotFound
		}
		return src, typ, nil
	}
	if !scalable[strings.ToLower(path.Ext(f.Name))] || fi.Size() > maxThumbSource {
		return asIs()
	}
	thumb, mark := s.thumbPath(r.ID, fileID, size), s.asIsPath(r.ID, fileID, size)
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
	scaled, ok := picture.Shrink(ctx, data, size.width, size.maxBytes)
	// Gone while it waited: nothing is known of the picture yet.
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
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
