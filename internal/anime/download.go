package anime

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/aaronlin0122/hako/internal/library"
)

// SavedFile is one file of a work to save: where it is on this computer,
// and its name in the ZIP.
type SavedFile struct {
	Path string
	Name string
}

// WorkFiles lists the video of every episode of a work that has one, and
// their subtitle files, by path, so that a video and the subtitles named
// after it sit together, each under its own name. Files no longer there are
// left out; with none left it fails as not found.
func (s *Service) WorkFiles(ctx context.Context, workID int64) (title string, files []SavedFile, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT title FROM works WHERE id = ?`, workID).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrWorkNotFound
	}
	if err != nil {
		return "", nil, err
	}
	root, err := s.animeRoot(ctx)
	if err != nil {
		return "", nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT e.path FROM episodes e
		WHERE e.work_id = ? AND e.path IS NOT NULL
		UNION
		SELECT t.path FROM episode_subtitles t JOIN episodes e ON e.id = t.episode_id
		WHERE e.work_id = ? AND e.path IS NOT NULL
		ORDER BY 1`, workID, workID)
	if err != nil {
		return "", nil, err
	}
	defer rows.Close()
	var rels []string
	for rows.Next() {
		var rel string
		if err := rows.Scan(&rel); err != nil {
			return "", nil, err
		}
		rels = append(rels, rel)
	}
	if err := rows.Err(); err != nil {
		return "", nil, err
	}
	taken := map[string]bool{}
	for _, rel := range rels {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if fi, err := os.Stat(abs); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		files = append(files, SavedFile{Path: abs, Name: freeName(path.Base(rel), taken)})
	}
	if len(files) == 0 {
		return "", nil, library.ErrFileMissing
	}
	return title, files, nil
}

// freeName is name, or with a number before its extension if a file
// already took it: two folders can hold files of the same name.
func freeName(name string, taken map[string]bool) string {
	ext := path.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for n := 2; taken[strings.ToLower(name)]; n++ {
		name = base + " (" + strconv.Itoa(n) + ")" + ext
	}
	taken[strings.ToLower(name)] = true
	return name
}
