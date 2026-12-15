package library

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/place"
)

// TrashOwn moves into dest, a new place in the library's trash, what of
// folder is an item's own: own lists its files and folders (full paths).
// When nothing else is in folder it moves whole. Otherwise only what is
// the item's moves, kept where it was inside dest, and the rest stays
// where it is: files put in the folder by hand and never imported (extras,
// another season) are not the item's to delete. A file in use stops it,
// and what moved before goes back.
func TrashOwn(folder string, own []string, dest string) error {
	mine := make(map[string]bool, len(own))
	for _, p := range own {
		mine[pathKey(p)] = true
	}
	isOwn := func(p string) bool {
		for q := p; ; {
			if mine[pathKey(q)] {
				return true
			}
			up := filepath.Dir(q)
			if up == q || !Within(folder, up) {
				return false
			}
			q = up
		}
	}
	var moves []string // what of folder is the item's, outermost first
	others := false
	err := filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case p == folder:
			return nil
		case isOwn(p):
			moves = append(moves, p)
			if d.IsDir() {
				return filepath.SkipDir
			}
		case !d.IsDir():
			others = true
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if !others {
		if err := os.Rename(folder, dest); err != nil {
			return place.InUse(err)
		}
		return nil
	}
	var moved [][2]string
	for _, p := range moves {
		rel, err := filepath.Rel(folder, p)
		if err == nil {
			to := filepath.Join(dest, rel)
			if err = os.MkdirAll(filepath.Dir(to), 0o755); err == nil {
				err = os.Rename(p, to)
			}
			if err == nil {
				moved = append(moved, [2]string{p, to})
				continue
			}
		}
		for i := len(moved) - 1; i >= 0; i-- {
			_ = os.Rename(moved[i][1], moved[i][0])
		}
		place.RemoveEmptyDirs(dest)
		return place.InUse(err)
	}
	// What the item's files leave empty goes; the rest of folder stays.
	place.RemoveEmptyDirs(folder)
	return nil
}

// Trash is a new place in the library's trash for what, named so the
// cleanup deletes it after 30 days.
func (st Status) Trash(what string) string {
	return filepath.Join(st.Root, filepath.FromSlash(TrashDir), strconv.FormatInt(time.Now().Unix(), 10)+"-"+what)
}

func pathKey(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(p)
	}
	return p
}
