package manga

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/aaronlin0122/hako/internal/library"
)

// SavedFile is a file to save and the name it is saved under.
type SavedFile struct {
	Path string
	// Name is '/'-separated: a folder volume keeps its layout under its
	// name.
	Name string
}

// VolumeFiles returns what saving a volume gives: its file, or a folder
// volume's files; and the volume's name, and its series' title.
func (s *Service) VolumeFiles(ctx context.Context, id int64) (title, name string, files []SavedFile, err error) {
	root, err := s.root(ctx)
	if err != nil {
		return "", "", nil, err
	}
	var rel string
	err = s.db.QueryRowContext(ctx, `SELECT m.title, v.name, v.path FROM manga_volumes v JOIN manga m ON m.id = v.manga_id
		WHERE v.id = ?`, id).Scan(&title, &name, &rel)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil, ErrVolumeNotFound
	}
	if err != nil {
		return "", "", nil, err
	}
	files = filesOf(abs(root, rel), path.Base(rel))
	if len(files) == 0 {
		return "", "", nil, library.ErrFileMissing
	}
	return title, name, files, nil
}

// SeriesFiles returns every volume's files with the series' title.
func (s *Service) SeriesFiles(ctx context.Context, id int64) (string, []SavedFile, error) {
	root, err := s.root(ctx)
	if err != nil {
		return "", nil, err
	}
	series, err := s.seriesByID(ctx, id)
	if err != nil {
		return "", nil, err
	}
	vols, _, err := s.volumes(ctx, id, 0, true)
	if err != nil {
		return "", nil, err
	}
	var rels []string
	for _, v := range vols {
		var rel string
		if err := s.db.QueryRowContext(ctx, `SELECT path FROM manga_volumes WHERE id = ?`, v.ID).Scan(&rel); err == nil {
			rels = append(rels, rel)
		}
	}
	var files []SavedFile
	for _, rel := range rels {
		files = append(files, filesOf(abs(root, rel), path.Base(rel))...)
	}
	if len(files) == 0 {
		return "", nil, library.ErrFileMissing
	}
	return series.title, files, nil
}

// filesOf lists the file at p, named name, or the files under the folder
// at p, named within it under name; nothing when it is gone.
func filesOf(p, name string) []SavedFile {
	fi, err := os.Stat(p)
	if err != nil {
		return nil
	}
	if !fi.IsDir() {
		return []SavedFile{{p, name}}
	}
	var out []SavedFile
	_ = filepath.WalkDir(p, func(f string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(p, f)
		out = append(out, SavedFile{f, name + "/" + filepath.ToSlash(rel)})
		return nil
	})
	slices.SortFunc(out, func(a, b SavedFile) int {
		if a.Name < b.Name {
			return -1
		}
		if a.Name > b.Name {
			return 1
		}
		return 0
	})
	return out
}
