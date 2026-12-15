package comic

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"

	"github.com/nwaples/rardecode/v2"
)

// rarDictionary caps the memory a RAR may ask for to unpack: far above
// what manga archives are made with.
const rarDictionary = 1 << 30

func rarError(err error) error {
	switch {
	case errors.Is(err, rardecode.ErrArchiveEncrypted), errors.Is(err, rardecode.ErrArchivedFileEncrypted),
		errors.Is(err, rardecode.ErrBadPassword):
		return ErrEncrypted
	}
	return ErrUnreadable
}

// onlyFile is a file system holding the one file at its path: a RAR marked
// as the first of several parts reads none of the files beside it, which
// are other volumes, not its parts.
type onlyFile string

func (o onlyFile) Open(name string) (fs.File, error) {
	if name != string(o) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return os.Open(name)
}

// rarOptions are what a RAR at p is read with.
func rarOptions(p string) []rardecode.Option {
	return []rardecode.Option{rardecode.MaxDictionarySize(rarDictionary), rardecode.FileSystem(onlyFile(p))}
}

// rarPages lists the pictures in a RAR.
func rarPages(p string) ([]string, error) {
	files, err := rardecode.List(p, rarOptions(p)...)
	if err != nil {
		return nil, rarError(err)
	}
	var names []string
	// unpacked is what walkRar unpacks to reach the last page so far: in
	// a solid RAR, every file before it as well.
	var unpacked, sofar uint64
	for _, f := range files {
		if f.IsDir {
			continue
		}
		page := !skipped(f.Name) && IsPicture(f.Name)
		if f.UnKnownSize && !page {
			sofar = maxUnpacked + 1
		} else if !f.UnKnownSize {
			sofar = addUnpacked(sofar, uint64(max(f.UnPackedSize, 0)))
		}
		if !page {
			continue
		}
		if f.Encrypted {
			return nil, ErrEncrypted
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

// walkRar unpacks a RAR from start to end, which a solid one needs, and
// passes on the pages as they come.
func walkRar(ctx context.Context, p string, pages []string, fn func(int, []byte) error) error {
	at := make(map[string]int, len(pages))
	for i, name := range pages {
		at[name] = i
	}
	r, err := rardecode.OpenReader(p, rarOptions(p)...)
	if err != nil {
		return rarError(err)
	}
	defer r.Close()
	for len(at) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return ErrUnreadable
		}
		if err != nil {
			return rarError(err)
		}
		i, ok := at[h.Name]
		if !ok {
			continue
		}
		delete(at, h.Name)
		if h.UnPackedSize > maxPageBytes && !h.UnKnownSize {
			return ErrPageTooLarge
		}
		data, err := readPage(r)
		if err != nil {
			return err
		}
		if err := fn(i, data); err != nil {
			return err
		}
	}
	return nil
}
