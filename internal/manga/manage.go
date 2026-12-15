package manga

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/place"
	"github.com/aaronlin0122/hako/internal/textfold"
)

// Summary is a series as the admin's list shows it.
type Summary struct {
	ID        int64
	BangumiID int64
	Title     string
	HasCover  bool
	CoverAt   int64
	R18       bool
	Volumes   int
	// Pending and Failed count volumes whose pages are not made yet, or
	// could not be.
	Pending, Failed int
	SizeBytes       int64
	UpdatedAt       time.Time
}

// List returns every series for the admin, latest changed first.
func (s *Service) List(ctx context.Context) ([]Summary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT m.id, coalesce(m.bangumi_id, 0), m.title, m.has_cover, m.cover_at, m.r18,
		COUNT(v.id), coalesce(SUM(v.view = 'pending'), 0), coalesce(SUM(v.view = 'failed'), 0),
		coalesce(SUM(v.size_bytes), 0), m.updated_at
		FROM manga m LEFT JOIN manga_volumes v ON v.manga_id = m.id
		GROUP BY m.id ORDER BY m.updated_at DESC, m.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Summary{}
	for rows.Next() {
		var m Summary
		var at int64
		if err := rows.Scan(&m.ID, &m.BangumiID, &m.Title, &m.HasCover, &m.CoverAt, &m.R18, &m.Volumes, &m.Pending,
			&m.Failed, &m.SizeBytes, &at); err != nil {
			return nil, err
		}
		m.UpdatedAt = time.Unix(at, 0)
		out = append(out, m)
	}
	return out, rows.Err()
}

// Edit is what the admin changes about a series.
type Edit struct {
	Title   string
	Summary string
	Authors string
	R18     bool
}

// Update changes a series' title, summary, authors and R18 mark. Its folder
// keeps its name.
func (s *Service) Update(ctx context.Context, id int64, e Edit) error {
	e.Title = strings.TrimSpace(e.Title)
	if e.Title == "" {
		return ErrTitleRequired
	}
	res, err := s.db.ExecContext(ctx, `UPDATE manga SET title = ?, summary = ?, authors = ?, r18 = ?, updated_at = ?
		WHERE id = ?`, e.Title, strings.TrimSpace(e.Summary), strings.TrimSpace(e.Authors), e.R18, time.Now().Unix(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrSeriesNotFound
	}
	return nil
}

// Refresh reads a series' summary, authors, date and volume count from
// Bangumi again, and its cover. Its title and R18 mark stay as they are.
func (s *Service) Refresh(ctx context.Context, id int64) error {
	var subject sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT bangumi_id FROM manga WHERE id = ?`, id).Scan(&subject)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrSeriesNotFound
	}
	if err != nil || !subject.Valid {
		return err
	}
	subj, err := s.bgm.Subject(ctx, subject.Int64)
	if err != nil {
		return err
	}
	md := fromSubject(subj)
	if _, err := s.db.ExecContext(ctx, `UPDATE manga SET original_title = ?, summary = ?, authors = ?, date = ?,
		total_volumes = ? WHERE id = ?`, md.originalTitle, md.summary, strings.Join(md.authors, "、"), md.date, md.volumes, id); err != nil {
		return err
	}
	if md.cover != "" {
		s.saveCover(ctx, id, md.cover)
	}
	return nil
}

// Matching returns the series whose title, original title, authors or
// folder contain q, Traditional and Simplified Chinese alike.
func (s *Service) Matching(ctx context.Context, q string) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, original_title, authors, folder FROM manga`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var (
			id                               int64
			title, original, authors, folder string
		)
		if err := rows.Scan(&id, &title, &original, &authors, &folder); err != nil {
			return nil, err
		}
		if textfold.Contains(title, q) || textfold.Contains(original, q) || textfold.Contains(authors, q) ||
			textfold.Contains(folder, q) {
			ids = append(ids, id)
		}
	}
	return ids, rows.Err()
}

// SetNumber changes which volume a volume is: 0 for none, sorted by name.
func (s *Service) SetNumber(ctx context.Context, volumeID int64, n float64) error {
	num := sql.NullFloat64{Float64: n, Valid: n > 0}
	if num.Valid {
		var taken bool
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM manga_volumes o JOIN manga_volumes v
			ON v.manga_id = o.manga_id WHERE v.id = ? AND o.id != v.id AND o.number = ?)`, volumeID, n).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return ErrNumberTaken
		}
	}
	res, err := s.db.ExecContext(ctx, `UPDATE manga_volumes SET number = ? WHERE id = ?`, num, volumeID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrVolumeNotFound
	}
	return nil
}

// Rebuild makes a volume's pages again, as for one that failed after its
// file was replaced.
func (s *Service) Rebuild(ctx context.Context, volumeID int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE manga_volumes SET view = 'pending', view_error = '' WHERE id = ?`, volumeID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrVolumeNotFound
	}
	return s.queueView(ctx, volumeID)
}

// RemoveSeries takes a series out of the library, with everyone's progress
// and its pages. With deleteFiles its volumes move to the library's trash,
// deleted for good after 30 days, with its folder unless something else was
// put in it. Files an import linked from elsewhere
// stay where they came from.
func (s *Service) RemoveSeries(ctx context.Context, id int64, deleteFiles bool) error {
	root, err := s.root(ctx)
	if err != nil {
		return err
	}
	series, err := s.seriesByID(ctx, id)
	if err != nil {
		return err
	}
	// An import still placing volumes would put them back in the folder.
	if err := s.Settled(ctx, id); err != nil {
		return err
	}
	ids, err := s.volumeIDs(ctx, id)
	if err != nil {
		return err
	}
	// The folder moves first: when a file in it is in use, the series stays
	// whole and the admin can try again.
	if deleteFiles && filepath.IsLocal(filepath.FromSlash(series.folder)) {
		st, err := s.lib.Status(ctx)
		if err != nil {
			return err
		}
		own, err := s.volumePaths(ctx, root, id)
		if err != nil {
			return err
		}
		if err := library.TrashOwn(abs(root, series.folder), own, st.Trash("manga-"+strconv.FormatInt(id, 10))); err != nil {
			return err
		}
	}
	// Its share links and finished imports go with the row (migration 0037).
	if _, err := s.db.ExecContext(ctx, `DELETE FROM manga WHERE id = ?`, id); err != nil {
		return err
	}
	for _, v := range ids {
		_ = os.RemoveAll(s.viewPath(v))
	}
	_ = os.Remove(s.coverPath(id))
	return nil
}

// RemoveVolume takes one volume out, as RemoveSeries does a series.
func (s *Service) RemoveVolume(ctx context.Context, id int64, deleteFile bool) error {
	root, err := s.root(ctx)
	if err != nil {
		return err
	}
	var rel string
	err = s.db.QueryRowContext(ctx, `SELECT path FROM manga_volumes WHERE id = ?`, id).Scan(&rel)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrVolumeNotFound
	}
	if err != nil {
		return err
	}
	if deleteFile && filepath.IsLocal(filepath.FromSlash(rel)) {
		if err := s.toTrash(ctx, abs(root, rel), "volume-"+strconv.FormatInt(id, 10)+"-"+filepath.Base(rel)); err != nil {
			return err
		}
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM manga_volumes WHERE id = ?`, id); err != nil {
		return err
	}
	_ = os.RemoveAll(s.viewPath(id))
	return nil
}

// volumePaths lists the series' volumes, files or folders, as full paths.
func (s *Service) volumePaths(ctx context.Context, root string, mangaID int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path FROM manga_volumes WHERE manga_id = ?`, mangaID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, abs(root, p))
	}
	return out, rows.Err()
}

func (s *Service) volumeIDs(ctx context.Context, mangaID int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM manga_volumes WHERE manga_id = ?`, mangaID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// toTrash moves what was removed into the library's trash, where the
// resource cleanup deletes it after 30 days.
func (s *Service) toTrash(ctx context.Context, p, what string) error {
	st, err := s.lib.Status(ctx)
	if err != nil {
		return err
	}
	trash := st.Trash(what)
	if err := os.MkdirAll(filepath.Dir(trash), 0o755); err != nil {
		return err
	}
	if err := os.Rename(p, trash); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return place.InUse(err)
	}
	return nil
}

// Settled returns jobs.ErrImporting while an import is still placing
// volumes into series id: its folder and files must stay where they are
// until then.
func (s *Service) Settled(ctx context.Context, id int64) error {
	return s.jobs.Idle(ctx, importJobKind, "mangaId", id)
}
