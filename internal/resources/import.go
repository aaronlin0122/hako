package resources

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/disk"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/place"
)

const importJobKind = "resource.import"

// ImportRequest adds a file or folder on this computer as a published
// resource.
type ImportRequest struct {
	Source string
	Mode   place.Mode
	Details
}

type importPayload struct {
	ResourceID int64      `json:"resourceId"`
	Source     string     `json:"source"`
	Mode       place.Mode `json:"mode"`
}

// sourceFile is one file found at an import source.
type sourceFile struct {
	path string
	name string // inside the resource, '/'-separated
	size int64
}

// scan lists the files at source: the file itself, or everything under the
// folder except hidden files.
func scan(source string) ([]sourceFile, error) {
	fi, err := os.Stat(source)
	if err != nil {
		return nil, library.ErrSourceNotFound
	}
	if !fi.IsDir() {
		return []sourceFile{{path: source, name: filepath.Base(source), size: fi.Size()}}, nil
	}
	var out []sourceFile
	err = filepath.WalkDir(source, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != source && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, p)
		if err != nil {
			return err
		}
		out = append(out, sourceFile{path: p, name: filepath.ToSlash(rel), size: info.Size()})
		return nil
	})
	return out, err
}

// ImportPreview is what importing a source would do.
type ImportPreview struct {
	// Title is the source's own name, the default resource name.
	Title      string
	FileCount  int
	TotalBytes int64
	// SameVolume is true when a link would be a hard link and a move a
	// rename.
	SameVolume bool
	// Linkable is false where the library's drive can hold no links
	// (FAT32, exFAT): then files are copied or moved.
	Linkable bool
	// InLibrary is true when the source is already inside the library,
	// dropped into a category folder by hand: it can only be moved.
	InLibrary bool
	FreeBytes uint64
}

// PreviewImport scans source for the admin to choose how to import it.
func (s *Service) PreviewImport(ctx context.Context, source string) (*ImportPreview, error) {
	source = filepath.Clean(strings.TrimSpace(source))
	if !filepath.IsAbs(source) {
		return nil, ErrSourceNotAbsolute
	}
	root, err := s.root(ctx)
	if err != nil {
		return nil, err
	}
	files, err := scan(source)
	if err != nil {
		return nil, err
	}
	inLibrary, err := s.checkSource(ctx, source)
	if err != nil {
		return nil, err
	}
	p := &ImportPreview{Title: filepath.Base(source), FileCount: len(files), InLibrary: inLibrary}
	for _, f := range files {
		p.TotalBytes += f.size
	}
	srcDir := source
	if fi, err := os.Stat(source); err == nil && !fi.IsDir() {
		srcDir = filepath.Dir(source)
	}
	p.SameVolume, _ = disk.SameVolume(srcDir, root)
	p.Linkable = disk.Linkable(srcDir, root)
	p.FreeBytes, _ = disk.Free(root)
	return p, nil
}

// checkSource reports whether source is already inside the library.
func (s *Service) checkSource(ctx context.Context, source string) (bool, error) {
	st, err := s.lib.Status(ctx)
	if err != nil {
		return false, err
	}
	if !st.Configured || !library.Within(st.Root, source) {
		return false, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT folder FROM resources WHERE folder NOT LIKE '.hako/%'`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	var taken []string
	for rows.Next() {
		var folder string
		if err := rows.Scan(&folder); err != nil {
			return false, err
		}
		taken = append(taken, folder)
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	return st.CheckSource(source, categoryDirs(st), taken)
}

// StartImport publishes the resource now, empty, and queues placing its
// files.
func (s *Service) StartImport(ctx context.Context, admin *auth.User, req ImportRequest) (resourceID, jobID int64, err error) {
	if !req.Mode.Valid() {
		return 0, 0, library.ErrInvalidMode
	}
	source := filepath.Clean(strings.TrimSpace(req.Source))
	if !filepath.IsAbs(source) {
		return 0, 0, ErrSourceNotAbsolute
	}
	if inLibrary, err := s.checkSource(ctx, source); err != nil {
		return 0, 0, err
	} else if inLibrary && req.Mode != place.ModeMove {
		return 0, 0, library.ErrMoveOnly
	}
	if req.Title == "" {
		req.Title = filepath.Base(source)
	}
	if err := req.clean(); err != nil {
		return 0, 0, err
	}
	files, err := scan(source)
	if err != nil {
		return 0, 0, err
	}
	if len(files) == 0 {
		return 0, 0, ErrNoFiles
	}
	if err := library.CheckWriting(ctx, source); err != nil {
		return 0, 0, err
	}
	root, err := s.root(ctx)
	if err != nil {
		return 0, 0, err
	}

	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	// Imported again before the first run placed it, a source would be
	// split between two resources, or leave the second empty.
	if err := s.jobs.Idle(ctx, importJobKind, "source", source); err != nil {
		return 0, 0, err
	}
	folder, err := s.importFolder(ctx, root, source, req.Category, req.Title)
	if err == nil {
		resourceID, err = s.insert(ctx, admin.ID, req.Details, Published, folder)
	}
	if err != nil {
		return 0, 0, err
	}
	jobID, err = s.jobs.Enqueue(ctx, importJobKind, req.Title,
		importPayload{ResourceID: resourceID, Source: source, Mode: req.Mode})
	if err != nil {
		// Nothing would ever fill it: take the empty resource back.
		_, _ = s.db.ExecContext(context.WithoutCancel(ctx), `DELETE FROM resources WHERE id = ?`, resourceID)
		return 0, 0, err
	}
	return resourceID, jobID, nil
}

// runImport places each file and records it. It is safe to run again: a
// file already in place is left as it is.
func (s *Service) runImport(ctx context.Context, job *jobs.Job, progress jobs.Progress) error {
	var p importPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return err
	}
	r, err := s.byID(ctx, p.ResourceID)
	if errors.Is(err, ErrNotFound) {
		return nil // deleted while queued
	}
	if err != nil {
		return err
	}
	root, err := s.root(ctx)
	if err != nil {
		return err
	}
	recorded := r.FileCount
	if p.Mode == place.ModeMove {
		if recorded, err = s.recordMoved(ctx, root, r, p.Source); err != nil {
			return err
		}
	}
	// The source is read again now: what came into it since the import was
	// asked for may not be done yet.
	if err := library.CheckWriting(ctx, p.Source); err != nil {
		return err
	}
	files, err := scan(p.Source)
	// A move finished on an earlier run took the source along. A source not
	// there before anything was placed is away (a drive not mounted yet):
	// the job fails, to be run again once it is back.
	if errors.Is(err, library.ErrSourceNotFound) && p.Mode == place.ModeMove && recorded > 0 {
		return nil
	}
	if err != nil {
		return err
	}
	var total, done int64
	for _, f := range files {
		total += f.size
	}
	progress(0, int(total))

	var failed []string
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		name, err := cleanName(f.name)
		if err == nil {
			dst := abs(root, r.folder+"/"+name)
			if err = os.MkdirAll(filepath.Dir(dst), 0o755); err == nil {
				var storage place.Storage
				start := done
				storage, err = place.Place(ctx, f.path, dst, p.Mode, func(n int64) {
					done += n
					progress(int(done), int(total))
				})
				done = start + f.size
				if err == nil {
					_, err = s.recordFile(ctx, r.ID, name, f.size, string(storage), f.path)
				}
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Warn("resource file not imported", "resource", r.ID, "file", f.name, "err", err)
			failed = append(failed, f.name)
		}
		progress(int(done), int(total))
	}
	if p.Mode == place.ModeMove && slices.ContainsFunc(library.ResourceDirs, func(dir string) bool { return library.Within(abs(root, dir), p.Source) }) {
		place.RemoveEmptyDirs(p.Source) // what was dropped into a category folder and is now sorted
	}
	s.coverFromPictures(ctx, r.ID)
	if len(failed) > 0 {
		return ErrFilesFailed.With("count", len(failed), "files", apperr.Names(failed))
	}
	return nil
}

// recordMoved records the files a move cut short on an earlier run placed
// in the resource's folder but did not record: their sources are gone, so
// scanning the source again would not find them. It returns how many files
// the resource has.
func (s *Service) recordMoved(ctx context.Context, root string, r *Resource, source string) (int, error) {
	dir := abs(root, r.folder)
	fi, err := os.Stat(source)
	gone := errors.Is(err, fs.ErrNotExist)
	folder := err == nil && fi.IsDir()
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p == dir {
			return filepath.SkipDir
		}
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() || strings.HasSuffix(d.Name(), place.PartSuffix) {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		var known bool
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM resource_files WHERE resource_id = ? AND name = ?)`,
			r.ID, name).Scan(&known); err != nil || known {
			return err
		}
		// A source gone altogether was this one file, or a folder of them.
		from := source
		if folder || gone && name != filepath.Base(source) {
			from = filepath.Join(source, rel)
		}
		if _, err := os.Stat(from); !errors.Is(err, fs.ErrNotExist) {
			return nil // still at its source: placed below
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		_, err = s.recordFile(ctx, r.ID, name, info.Size(), string(place.StorageMove), from)
		return err
	})
	if err != nil {
		return 0, err
	}
	var n int
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM resource_files WHERE resource_id = ?`, r.ID).Scan(&n)
	return n, err
}

// importFolder is where an import goes. A folder dropped into the right
// category folder under the name it will have stays where it is.
func (s *Service) importFolder(ctx context.Context, root, source string, c Category, title string) (string, error) {
	want := path.Join(c.Dir(), place.SafeName(title))
	if fi, err := os.Stat(source); err == nil && fi.IsDir() && library.Within(abs(root, want), source) && library.Within(source, abs(root, want)) {
		var n int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM resources WHERE fold(folder) = fold(?)`, want).Scan(&n); err != nil {
			return "", err
		}
		if n == 0 {
			return want, nil
		}
	}
	return s.publishedFolder(ctx, root, c, title, 0)
}

// categoryDirs are the full paths of the category folders.
func categoryDirs(st library.Status) []string {
	dirs := make([]string, len(library.ResourceDirs))
	for i, name := range library.ResourceDirs {
		dirs[i] = st.Dir(name)
	}
	return dirs
}
