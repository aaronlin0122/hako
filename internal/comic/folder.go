package comic

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
)

// folderPages lists the pictures in a folder and the folders in it, by
// their path within it.
func folderPages(dir string) ([]string, error) {
	var names []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if rel != "." && skipped(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && IsPicture(rel) {
			names = append(names, rel)
		}
		return nil
	})
	if err != nil {
		return nil, ErrUnreadable
	}
	sortPages(names)
	return names, nil
}

func walkFolder(ctx context.Context, dir string, pages []string, fn func(int, []byte) error) error {
	for i, rel := range pages {
		if err := ctx.Err(); err != nil {
			return err
		}
		f, err := os.Open(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return ErrUnreadable
		}
		data, err := readPage(f)
		f.Close()
		if err != nil {
			return err
		}
		if err := fn(i, data); err != nil {
			return err
		}
	}
	return nil
}
