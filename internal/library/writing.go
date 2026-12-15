package library

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/aaronlin0122/hako/internal/apperr"
)

// ErrSourceWriting is a source with a file another program has open for
// writing: most likely a copy or download not yet done, or a document
// open in its editor. Its path parameter names the file.
var ErrSourceWriting = apperr.New(apperr.Conflict, "source_writing")

// ErrSourceDownloading is a source with a download not yet done: a file a
// download program writes until it is, or one beside a file it is filling
// in. Its path parameter names the file.
var ErrSourceDownloading = apperr.New(apperr.Conflict, "source_downloading")

// downloadSuffixes end the files download programs keep until a download is
// done: browsers, BitTorrent clients (qBittorrent, µTorrent, BitComet),
// aria2, Thunder (迅雷) and Baidu Netdisk.
var downloadSuffixes = []string{".part", ".crdownload", ".opdownload", ".download", ".!qb", ".!ut", ".bc!",
	".aria2", ".xltd", ".downloading"}

// Downloading reports whether name is a download program's file for a
// download not yet done.
func Downloading(name string) bool {
	lower := strings.ToLower(name)
	return slices.ContainsFunc(downloadSuffixes, func(s string) bool { return strings.HasSuffix(lower, s) })
}

// CheckWriting fails with ErrSourceDownloading for a download not yet done
// at or under one of paths, and with ErrSourceWriting when a program still
// has a file there open for writing. Only Windows says the latter; it is
// not checked elsewhere.
func CheckWriting(ctx context.Context, paths ...string) error {
	for _, p := range paths {
		// A file chosen alone may be the one a download is filling in: aria2
		// and Firefox keep their own files beside it.
		for _, s := range []string{".aria2", ".part"} {
			if _, err := os.Stat(p + s); err == nil {
				return ErrSourceDownloading.With("path", p+s)
			}
		}
		err := filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil // what cannot be read fails the import with its own error
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if !d.Type().IsRegular() {
				return nil
			}
			if Downloading(d.Name()) {
				return ErrSourceDownloading.With("path", path)
			}
			if beingWritten(path) {
				return ErrSourceWriting.With("path", path)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}
