// Package place puts a file from this computer into the library: as a
// link, a copy, or by moving it.
package place

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/disk"
)

// Mode is how a file on this computer gets into the library.
type Mode string

// The three import modes the admin chooses between.
const (
	ModeLink Mode = "link"
	ModeCopy Mode = "copy"
	ModeMove Mode = "move"
)

// Valid reports whether m is one of the three modes.
func (m Mode) Valid() bool { return m == ModeLink || m == ModeCopy || m == ModeMove }

// Storage records how a placed file ended up in the library.
type Storage string

// Values stored with each placed file.
const (
	StorageHardlink Storage = "hardlink"
	StorageSymlink  Storage = "symlink"
	StorageCopy     Storage = "copy"
	StorageMove     Storage = "move"
)

// ErrNotEnoughSpace is returned before copying when the library's volume is
// too full.
var ErrNotEnoughSpace = apperr.New(apperr.Invalid, "not_enough_space")

// ErrTaken is returned when another file already holds dst.
var ErrTaken = errors.New("another file is already there")

// PartSuffix ends the name of a copy still being written. One older than a
// day was cut short by a crash; the cleanup deletes it.
const PartSuffix = ".hako-part"

// rename is os.Rename; tests replace it to act as if the volumes differ.
var rename = os.Rename

// Place puts src at dst using mode. dst's folder must exist. It is safe to
// call again after an interruption: a dst that is already the same file, or
// a finished copy of it, is left as it is. copied reports bytes as a copy
// proceeds.
func Place(ctx context.Context, src, dst string, mode Mode, copied func(n int64)) (Storage, error) {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return "", err
	}
	if dstInfo, err := os.Stat(dst); err == nil {
		if os.SameFile(srcInfo, dstInfo) {
			if mode == ModeMove {
				// A link at dst to src, as link mode would have put it:
				// the file itself takes the link's place, or the library
				// would lose it once src goes.
				if l, err := os.Lstat(dst); err == nil && l.Mode()&os.ModeSymlink != 0 {
					return StorageMove, rename(src, dst)
				}
				// Already where it belongs, though perhaps spelled in
				// another case, which Windows sees as the same name; the
				// rename gives it the one asked for.
				if filepath.Base(src) != filepath.Base(dst) {
					return StorageMove, rename(src, dst)
				}
				return StorageMove, nil
			}
			return linkKind(dst), nil
		}
		same, err := sameContent(ctx, src, dst, srcInfo, dstInfo)
		if err != nil {
			return "", err
		}
		if same {
			// Finished on an earlier run: a copy, or a move that had not yet
			// removed its source.
			if mode == ModeMove {
				return StorageMove, os.Remove(src)
			}
			return StorageCopy, nil
		}
		return "", fmt.Errorf("%s: %w", filepath.Base(dst), ErrTaken)
	}
	if _, err := os.Lstat(dst); err == nil {
		// A symbolic link whose target is gone: replace it.
		if err := os.Remove(dst); err != nil {
			return "", err
		}
	}

	switch mode {
	case ModeLink:
		if err := os.Link(src, dst); err == nil {
			return StorageHardlink, nil
		}
		// Another volume, or a file system without hard links.
		abs, err := filepath.Abs(src)
		if err != nil {
			return "", err
		}
		return StorageSymlink, os.Symlink(abs, dst)
	case ModeCopy:
		_, err := copyFile(ctx, src, dst, srcInfo.Size(), copied)
		return StorageCopy, err
	case ModeMove:
		err := rename(src, dst)
		if err == nil {
			return StorageMove, nil
		}
		// Open in another program, or still being written: copying it would
		// leave two copies, or a cut-short one, in the library.
		if !otherVolume(err) {
			return "", InUse(err)
		}
		// Another volume: copy, check, then delete the source.
		sum, err := copyFile(ctx, src, dst, srcInfo.Size(), copied)
		if err != nil {
			return "", err
		}
		check, err := hashFile(ctx, dst)
		if err != nil {
			return "", err
		}
		if !bytes.Equal(sum, check) {
			_ = os.Remove(dst)
			return "", fmt.Errorf("%s: the copy differs from the source, which was kept", filepath.Base(src))
		}
		return StorageMove, os.Remove(src)
	}
	return "", fmt.Errorf("unknown mode %q", mode)
}

// RemoveEmptyDirs deletes dir and the folders under it, from the bottom
// up, as long as they hold nothing: what a move leaves behind. A folder
// with anything left in it stays, with its parents.
func RemoveEmptyDirs(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			RemoveEmptyDirs(filepath.Join(dir, e.Name()))
		}
	}
	_ = os.Remove(dir) // fails, as it should, unless empty
}

// sameContent reports whether two files hold the same bytes. A file of the
// same size is not enough: a corrected subtitle is often as long as the
// one it replaces, and a move would delete it.
func sameContent(ctx context.Context, a, b string, aInfo, bInfo os.FileInfo) (bool, error) {
	if aInfo.Size() != bInfo.Size() {
		return false, nil
	}
	sa, err := hashFile(ctx, a)
	if err != nil {
		return false, err
	}
	sb, err := hashFile(ctx, b)
	if err != nil {
		return false, err
	}
	return bytes.Equal(sa, sb), nil
}

func linkKind(dst string) Storage {
	if fi, err := os.Lstat(dst); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return StorageSymlink
	}
	return StorageHardlink
}

// copyFile copies through a temporary name, so a half-copied file never
// sits at dst, and returns the SHA-256 of what it read.
func copyFile(ctx context.Context, src, dst string, size int64, copied func(n int64)) ([]byte, error) {
	if free, err := disk.Free(filepath.Dir(dst)); err == nil && uint64(size) > free {
		return nil, ErrNotEnoughSpace
	}
	in, err := openSource(src)
	if err != nil {
		return nil, InUse(err)
	}
	defer in.Close()
	tmp := dst + PartSuffix
	out, err := os.Create(tmp)
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	_, err = io.Copy(out, &progressReader{ctx: ctx, r: io.TeeReader(in, h), report: copied})
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return h.Sum(nil), nil
}

func hashFile(ctx context.Context, path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, &progressReader{ctx: ctx, r: f}); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

// progressReader reports bytes read and stops when ctx is cancelled.
type progressReader struct {
	ctx    context.Context
	r      io.Reader
	report func(n int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := p.r.Read(b)
	if n > 0 && p.report != nil {
		p.report(int64(n))
	}
	return n, err
}
