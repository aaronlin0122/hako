package library

import (
	"context"
	"io/fs"
	"path/filepath"

	"github.com/aaronlin0122/hako/internal/apperr"
)

// ErrSourceWriting is a source with a file another program has open for
// writing: most likely a copy or download not yet done, or a document
// open in its editor. Its path parameter names the file.
var ErrSourceWriting = apperr.New(apperr.Conflict, "source_writing")

// CheckWriting fails with ErrSourceWriting when a program still has a file
// at or under one of paths open for writing. Only Windows says so; it is
// not checked elsewhere.
func CheckWriting(ctx context.Context, paths ...string) error {
	for _, p := range paths {
		err := filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil // what cannot be read fails the import with its own error
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if d.Type().IsRegular() && beingWritten(path) {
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
