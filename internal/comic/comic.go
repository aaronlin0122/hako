// Package comic reads a volume of manga, in any of the forms it comes in
// (a ZIP or CBZ, a RAR or CBR, a 7z or CB7, a folder of pictures, a PDF of scans, an
// EPUB of pictures), as its pages in reading order, and makes the smaller
// pages the site shows.
package comic

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/library"
)

// Format is the form a volume comes in.
type Format string

// The forms a volume can come in.
const (
	FormatZip    Format = "zip"
	FormatRar    Format = "rar"
	Format7z     Format = "7z"
	FormatFolder Format = "folder"
	FormatPDF    Format = "pdf"
	FormatEPUB   Format = "epub"
)

// Errors of reading a volume.
var (
	ErrUnknownFormat = apperr.New(apperr.Invalid, "comic_unknown_format")
	ErrNoPages       = apperr.New(apperr.Invalid, "comic_no_pages")
	ErrEncrypted     = apperr.New(apperr.Invalid, "comic_encrypted")
	ErrNotPictures   = apperr.New(apperr.Invalid, "comic_not_pictures")
	ErrUnreadable    = apperr.New(apperr.Invalid, "comic_unreadable")
	ErrPageTooLarge  = apperr.New(apperr.TooLarge, "comic_page_too_large")
	ErrPDFTooLarge   = apperr.New(apperr.TooLarge, "comic_pdf_too_large")
	// ErrTooLarge is a volume that would unpack to more than maxUnpacked.
	ErrTooLarge = apperr.New(apperr.TooLarge, "comic_too_large")
	// ErrViewTooLarge is a volume whose pages, made for reading, would
	// take far more room than the volume itself.
	ErrViewTooLarge = apperr.New(apperr.TooLarge, "comic_view_too_large")
)

// Limits on what a volume may hold: a page's file, and the number of pages.
const (
	maxPageBytes = 64 << 20
	maxPages     = 5000
	// maxUnpacked is the most an archive may unpack to on the way to its
	// last page, pages and whatever lies between them.
	maxUnpacked = 4 << 30
)

// addUnpacked adds an entry's size as its header gives it to a running
// total, stopping just past maxUnpacked: made-up sizes near 2^64 would
// otherwise wrap the sum back under the limit.
func addUnpacked(total, n uint64) uint64 {
	if n > maxUnpacked || total+n > maxUnpacked {
		return maxUnpacked + 1
	}
	return total + n
}

// formats maps a file's extension to its form.
var formats = map[string]Format{
	".zip": FormatZip, ".cbz": FormatZip,
	".rar": FormatRar, ".cbr": FormatRar,
	".7z": Format7z, ".cb7": Format7z,
	".pdf":  FormatPDF,
	".epub": FormatEPUB,
}

// FormatOf returns the form of the file or folder at p, and false when it
// is not one a volume comes in. A folder is a volume whatever it holds.
func FormatOf(p string) (Format, bool) {
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		return FormatFolder, true
	}
	f, ok := formats[strings.ToLower(filepath.Ext(p))]
	return f, ok
}

// IsVolumeFile reports whether a file's name says it is a volume.
func IsVolumeFile(name string) bool {
	_, ok := formats[strings.ToLower(filepath.Ext(name))]
	return ok
}

// pictureExts are the pictures a page can be; the site decodes all of them.
var pictureExts = []string{".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp"}

// IsPicture reports whether a file's name says it is a page.
func IsPicture(name string) bool {
	return slices.Contains(pictureExts, strings.ToLower(path.Ext(name)))
}

// skipped reports whether an entry of an archive or folder is not part of
// the book, whatever its name: what macOS and Windows leave beside files,
// and hidden files.
func skipped(name string) bool {
	for part := range strings.SplitSeq(name, "/") {
		if strings.HasPrefix(part, ".") || part == "__MACOSX" || strings.EqualFold(part, "thumbs.db") {
			return true
		}
	}
	return false
}

// sortPages puts page names in reading order, as Explorer sorts them.
func sortPages(names []string) {
	slices.SortStableFunc(names, library.NaturalCompare)
}

// Volume is a book opened for its pages.
type Volume struct {
	Path   string
	Format Format
	// pages are the pages' names within the volume, in reading order; a
	// PDF has none, its pages being numbered.
	pages []string
	count int
}

// Open lists the pages of the volume at p.
func Open(ctx context.Context, p string) (*Volume, error) {
	f, ok := FormatOf(p)
	if !ok {
		return nil, ErrUnknownFormat
	}
	v := &Volume{Path: p, Format: f}
	var err error
	switch f {
	case FormatZip:
		v.pages, err = zipPages(p)
	case FormatRar:
		v.pages, err = rarPages(p)
	case Format7z:
		v.pages, err = sevenZipPages(p)
	case FormatFolder:
		v.pages, err = folderPages(p)
	case FormatEPUB:
		v.pages, err = epubPages(p)
	case FormatPDF:
		v.count, err = pdfPages(ctx, p)
	}
	if err != nil {
		return nil, err
	}
	if v.pages != nil {
		v.count = len(v.pages)
	}
	if v.count == 0 {
		return nil, ErrNoPages
	}
	if v.count > maxPages {
		return nil, ErrUnreadable
	}
	return v, nil
}

// Pages is how many pages the volume has: for a PDF, how many it has at
// most, a page with no picture on it being left out.
func (v *Volume) Pages() int { return v.count }

// Walk calls fn with every page's file and its place in reading order, in
// whatever order the volume reads fastest. An error from fn stops it.
func (v *Volume) Walk(ctx context.Context, fn func(i int, data []byte) error) error {
	switch v.Format {
	case FormatZip, FormatEPUB:
		return walkZip(ctx, v.Path, v.pages, fn)
	case FormatRar:
		return walkRar(ctx, v.Path, v.pages, fn)
	case Format7z:
		return walkSevenZip(ctx, v.Path, v.pages, fn)
	case FormatFolder:
		return walkFolder(ctx, v.Path, v.pages, fn)
	case FormatPDF:
		return walkPDF(ctx, v.Path, fn)
	}
	return ErrUnknownFormat
}
