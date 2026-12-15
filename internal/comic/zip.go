package comic

import (
	"archive/zip"
	"context"
	"io"
)

// zipPages lists the pictures in a ZIP.
func zipPages(p string) ([]string, error) {
	r, err := zip.OpenReader(p)
	if err != nil {
		return nil, ErrUnreadable
	}
	defer r.Close()
	var names []string
	var unpacked uint64
	for _, f := range r.File {
		if f.FileInfo().IsDir() || skipped(f.Name) || !IsPicture(f.Name) {
			continue
		}
		if f.Flags&0x1 != 0 {
			return nil, ErrEncrypted
		}
		names = append(names, f.Name)
		// archive/zip refuses an entry that unpacks past the size its
		// header gives, so the headers' sum holds.
		unpacked = addUnpacked(unpacked, f.UncompressedSize64)
	}
	if unpacked > maxUnpacked {
		return nil, ErrTooLarge
	}
	sortPages(names)
	return names, nil
}

// walkZip reads the named entries of a ZIP, which are the pages in order.
func walkZip(ctx context.Context, p string, pages []string, fn func(int, []byte) error) error {
	r, err := zip.OpenReader(p)
	if err != nil {
		return ErrUnreadable
	}
	defer r.Close()
	files := map[string]*zip.File{}
	for _, f := range r.File {
		files[f.Name] = f
	}
	for i, name := range pages {
		if err := ctx.Err(); err != nil {
			return err
		}
		f := files[name]
		if f == nil {
			return ErrUnreadable
		}
		if f.UncompressedSize64 > maxPageBytes {
			return ErrPageTooLarge
		}
		rc, err := f.Open()
		if err != nil {
			return ErrUnreadable
		}
		data, err := readPage(rc)
		rc.Close()
		if err != nil {
			return err
		}
		if err := fn(i, data); err != nil {
			return err
		}
	}
	return nil
}

// readPage reads a page's file, refusing one over maxPageBytes whatever
// its header claimed.
func readPage(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxPageBytes+1))
	if err != nil {
		return nil, ErrUnreadable
	}
	if len(data) > maxPageBytes {
		return nil, ErrPageTooLarge
	}
	return data, nil
}
