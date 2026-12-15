package comic

import (
	"context"
	"errors"
	"io"

	"github.com/bodgit/sevenzip"
)

func sevenZipError(err error) error {
	if re := (*sevenzip.ReadError)(nil); errors.As(err, &re) && re.Encrypted {
		return ErrEncrypted
	}
	return ErrUnreadable
}

// sevenZipPages lists the pictures in a 7z.
func sevenZipPages(p string) ([]string, error) {
	r, err := sevenzip.OpenReader(p)
	if err != nil {
		return nil, sevenZipError(err)
	}
	defer r.Close()
	var names []string
	// unpacked is what walkSevenZip unpacks to reach the last page so
	// far: in a solid 7z, every file before it as well.
	var unpacked, sofar uint64
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		sofar = addUnpacked(sofar, f.UncompressedSize)
		if skipped(f.Name) || !IsPicture(f.Name) {
			continue
		}
		names = append(names, f.Name)
		unpacked = sofar
	}
	if unpacked > maxUnpacked {
		return nil, ErrTooLarge
	}
	sortPages(names)
	return names, nil
}

// walkSevenZip reads the pages in the order they lie in the archive: a
// solid 7z unpacks a whole stream to reach a file, so going back would
// unpack it again.
func walkSevenZip(ctx context.Context, p string, pages []string, fn func(int, []byte) error) error {
	at := make(map[string]int, len(pages))
	for i, name := range pages {
		at[name] = i
	}
	r, err := sevenzip.OpenReader(p)
	if err != nil {
		return sevenZipError(err)
	}
	defer r.Close()
	for _, f := range r.File {
		i, ok := at[f.Name]
		if !ok {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		delete(at, f.Name)
		if f.UncompressedSize > maxPageBytes {
			return ErrPageTooLarge
		}
		rc, err := f.Open()
		if err != nil {
			return sevenZipError(err)
		}
		// Read here rather than by readPage, which cannot tell a missing
		// password from a broken file.
		data, err := io.ReadAll(io.LimitReader(rc, maxPageBytes+1))
		rc.Close()
		if err != nil {
			return sevenZipError(err)
		}
		if len(data) > maxPageBytes {
			return ErrPageTooLarge
		}
		if err := fn(i, data); err != nil {
			return err
		}
	}
	if len(at) > 0 {
		return ErrUnreadable
	}
	return nil
}
