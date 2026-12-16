package manga

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"os"
	"slices"
	"time"

	"github.com/aaronlin0122/hako/internal/comic"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/textfold"
)

// Card is a series as a tile shows it.
type Card struct {
	ID       int64
	Title    string
	Authors  string
	HasCover bool
	CoverAt  int64
	// Volumes is how many volumes can be read.
	Volumes int
	R18     bool
	// AddedAt is the Unix time its latest readable volume came in.
	AddedAt int64
}

// ShelfItem is a series on the shelf with the user's way through it.
type ShelfItem struct {
	Card
	// Read is how many volumes the user has finished.
	Read    int
	Started bool
}

// VolumeRef names a volume briefly.
type VolumeRef struct {
	ID     int64
	Number float64
	Name   string
}

// ContinueItem is a place a user can pick up reading.
type ContinueItem struct {
	Series Card
	Volume VolumeRef
	// Page is where to open it, from 0; Pages how many it has.
	Page, Pages int
}

// Home is the manga page.
type Home struct {
	Continue []ContinueItem
	// Series lists every series with a volume to read, latest added first.
	Series []ShelfItem
}

// Volume is a volume with the user's progress in it.
type Volume struct {
	VolumeRef
	Format comic.Format
	Size   int64
	Pages  int
	// View is pending, ready or failed; ViewError says why it failed.
	View      string
	ViewError string
	Page      int
	Started   bool
	Finished  bool
}

// Detail is the series page.
type Detail struct {
	Card
	OriginalTitle string
	Summary       string
	Date          string
	TotalVolumes  int
	Volumes       []Volume
	// Next is where reading goes on: the volume part read, or the first
	// unread after those finished; nil once all are finished.
	Next *ContinueItem
}

// Reader is what the reader needs of a volume.
type Reader struct {
	VolumeRef
	MangaID int64
	Title   string
	ViewAt  int64
	Pages   []comic.Page
	// Page is where the user left off; Finished, whether they read it all.
	Page       int
	Finished   bool
	Prev, Next *VolumeRef
}

const cardColumns = `m.id, m.title, m.authors, m.has_cover, m.cover_at,
	(SELECT COUNT(*) FROM manga_volumes v WHERE v.manga_id = m.id AND v.view = 'ready'), m.r18,
	(SELECT COALESCE(MAX(v.added_at), 0) FROM manga_volumes v WHERE v.manga_id = m.id AND v.view = 'ready')`

// shown keeps series marked R18 out unless the first parameter, whether the
// user may see them, is true.
const shown = `(? OR m.r18 = 0)`

// readable keeps series with a volume to read.
const readable = `EXISTS (SELECT 1 FROM manga_volumes v WHERE v.manga_id = m.id AND v.view = 'ready')`

// order sorts volumes for reading: by number, then those without one by
// name.
func order(a, b VolumeRef) int {
	switch {
	case a.Number > 0 && b.Number > 0:
		return cmp.Or(cmp.Compare(a.Number, b.Number), library.NaturalCompare(a.Name, b.Name))
	case a.Number > 0:
		return -1
	case b.Number > 0:
		return 1
	}
	return library.NaturalCompare(a.Name, b.Name)
}

// progress is a user's place in one volume.
type progress struct {
	page     int
	finished bool
	at       int64
}

// volumes lists a series' volumes in reading order with userID's progress;
// those not ready to read only if all.
func (s *Service) volumes(ctx context.Context, mangaID, userID int64, all bool) ([]Volume, map[int64]progress, error) {
	q := `SELECT v.id, coalesce(v.number, 0), v.name, v.format, v.size_bytes, v.pages, v.view, v.view_error,
		p.page, p.finished, p.updated_at
		FROM manga_volumes v LEFT JOIN manga_progress p ON p.volume_id = v.id AND p.user_id = ?
		WHERE v.manga_id = ?`
	if !all {
		q += ` AND v.view = 'ready'`
	}
	rows, err := s.db.QueryContext(ctx, q, userID, mangaID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var out []Volume
	seen := map[int64]progress{}
	for rows.Next() {
		var v Volume
		var page sql.NullInt64
		var finished sql.NullBool
		var at sql.NullInt64
		if err := rows.Scan(&v.ID, &v.Number, &v.Name, &v.Format, &v.Size, &v.Pages, &v.View, &v.ViewError,
			&page, &finished, &at); err != nil {
			return nil, nil, err
		}
		if page.Valid {
			v.Page, v.Finished, v.Started = int(page.Int64), finished.Bool, true
			seen[v.ID] = progress{int(page.Int64), finished.Bool, at.Int64}
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	slices.SortFunc(out, func(a, b Volume) int { return order(a.VolumeRef, b.VolumeRef) })
	return out, seen, nil
}

// next is where reading goes on in vols, given in reading order, and at
// which page: after the volume read last, the volume itself while
// unfinished or read again part way, else the first one after it not
// finished, else, reading it all again, the next one; nil when there is
// none.
func next(vols []Volume, seen map[int64]progress) (*Volume, int) {
	last := -1
	var at int64
	for i, v := range vols {
		if p, ok := seen[v.ID]; ok && p.at >= at {
			last, at = i, p.at
		}
	}
	if last < 0 {
		return nil, 0
	}
	if v := &vols[last]; v.View == "ready" && (!v.Finished || rereading(v)) {
		return v, v.Page
	}
	again := -1
	for i := last + 1; i < len(vols); i++ {
		if vols[i].View != "ready" {
			continue
		}
		if !vols[i].Finished {
			return &vols[i], vols[i].Page
		}
		if again < 0 {
			again = i
		}
	}
	if again >= 0 {
		return &vols[again], 0
	}
	return nil, 0
}

// rereading reports whether a volume read before is being read again: its
// place is between its first page and its last, where finishing left it.
func rereading(v *Volume) bool {
	return v.Finished && v.Page > 0 && v.Page < v.Pages-1
}

// Home lists where userID left off and every series with a volume to
// read; those marked R18 only if r18.
func (s *Service) Home(ctx context.Context, userID int64, r18 bool) (*Home, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+cardColumns+`,
		(SELECT COUNT(*) FROM manga_progress p JOIN manga_volumes v ON v.id = p.volume_id
			WHERE v.manga_id = m.id AND p.user_id = ? AND p.finished = 1),
		EXISTS (SELECT 1 FROM manga_progress p JOIN manga_volumes v ON v.id = p.volume_id
			WHERE v.manga_id = m.id AND p.user_id = ?),
		(SELECT MAX(p.updated_at) FROM manga_progress p JOIN manga_volumes v ON v.id = p.volume_id
			WHERE v.manga_id = m.id AND p.user_id = ?),
		(SELECT hidden_at FROM manga_continue_hidden h WHERE h.manga_id = m.id AND h.user_id = ?)
		FROM manga m WHERE `+readable+` AND `+shown+` ORDER BY m.updated_at DESC, m.id DESC`,
		userID, userID, userID, userID, r18)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	h := &Home{Series: []ShelfItem{}, Continue: []ContinueItem{}}
	type recent struct {
		card Card
		at   int64
	}
	var read []recent
	for rows.Next() {
		var it ShelfItem
		var last, hidden sql.NullInt64
		if err := rows.Scan(&it.ID, &it.Title, &it.Authors, &it.HasCover, &it.CoverAt, &it.Volumes, &it.R18, &it.AddedAt,
			&it.Read, &it.Started, &last, &hidden); err != nil {
			return nil, err
		}
		h.Series = append(h.Series, it)
		// Taken out and not read since.
		if last.Valid && (!hidden.Valid || last.Int64 > hidden.Int64) {
			read = append(read, recent{it.Card, last.Int64})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	slices.SortFunc(read, func(a, b recent) int { return cmp.Compare(b.at, a.at) })
	// Series read to the end take no place: one still being read is not
	// pushed out by them.
	for _, r := range read {
		if len(h.Continue) == continueMax {
			break
		}
		vols, seen, err := s.volumes(ctx, r.card.ID, userID, false)
		if err != nil {
			return nil, err
		}
		if v, page := next(vols, seen); v != nil {
			h.Continue = append(h.Continue, ContinueItem{Series: r.card, Volume: v.VolumeRef, Page: page, Pages: v.Pages})
		}
	}
	return h, nil
}

// continueMax is how many series 繼續閱讀 shows.
const continueMax = 12

// HideFromContinue takes a series out of the user's continue reading until
// they read it again. Their progress stays.
func (s *Service) HideFromContinue(ctx context.Context, userID, mangaID int64) error {
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM manga WHERE id = ?)`, mangaID).
		Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrSeriesNotFound
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO manga_continue_hidden (user_id, manga_id, hidden_at) VALUES (?, ?, ?)
		ON CONFLICT (user_id, manga_id) DO UPDATE SET hidden_at = excluded.hidden_at`,
		userID, mangaID, time.Now().UnixMilli())
	return err
}

// Series returns a series with all its volumes and userID's progress.
func (s *Service) Series(ctx context.Context, id, userID int64) (*Detail, error) {
	var d Detail
	var err error
	row := s.db.QueryRowContext(ctx, `SELECT `+cardColumns+`, m.original_title, m.summary, m.date, m.total_volumes
		FROM manga m WHERE m.id = ?`, id)
	err = row.Scan(&d.ID, &d.Title, &d.Authors, &d.HasCover, &d.CoverAt, &d.Card.Volumes, &d.R18, &d.AddedAt,
		&d.OriginalTitle, &d.Summary, &d.Date, &d.TotalVolumes)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSeriesNotFound
	}
	if err != nil {
		return nil, err
	}
	vols, seen, err := s.volumes(ctx, id, userID, true)
	if err != nil {
		return nil, err
	}
	d.Volumes = vols
	if v, page := next(vols, seen); v != nil {
		d.Next = &ContinueItem{Series: d.Card, Volume: v.VolumeRef, Page: page, Pages: v.Pages}
	} else if len(seen) == 0 {
		for _, v := range vols {
			if v.View == "ready" {
				d.Next = &ContinueItem{Series: d.Card, Volume: v.VolumeRef, Pages: v.Pages}
				break
			}
		}
	}
	return &d, nil
}

// Volume returns what the reader needs of a volume ready to read.
func (s *Service) Volume(ctx context.Context, id, userID int64) (*Reader, error) {
	var r Reader
	var view string
	err := s.db.QueryRowContext(ctx, `SELECT v.manga_id, m.title, v.view, v.view_at FROM manga_volumes v
		JOIN manga m ON m.id = v.manga_id WHERE v.id = ?`, id).Scan(&r.MangaID, &r.Title, &view, &r.ViewAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVolumeNotFound
	}
	if err != nil {
		return nil, err
	}
	if view != "ready" {
		return nil, ErrNotReady
	}
	vols, _, err := s.volumes(ctx, r.MangaID, userID, false)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(vols, func(v Volume) bool { return v.ID == id })
	if i < 0 {
		return nil, ErrVolumeNotFound
	}
	r.VolumeRef, r.Page, r.Finished = vols[i].VolumeRef, vols[i].Page, vols[i].Finished
	if i > 0 {
		r.Prev = &vols[i-1].VolumeRef
	}
	if i+1 < len(vols) {
		r.Next = &vols[i+1].VolumeRef
	}
	dir, err := s.madeView(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.Pages, err = comic.ReadView(dir); err != nil {
		return nil, ErrNotReady
	}
	return &r, nil
}

// PageFile returns the file of page n (from 0) of a volume's view.
func (s *Service) PageFile(ctx context.Context, volumeID int64, n int) (string, error) {
	var pages int
	var view string
	err := s.db.QueryRowContext(ctx, `SELECT pages, view FROM manga_volumes WHERE id = ?`, volumeID).Scan(&pages, &view)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrVolumeNotFound
	}
	if err != nil {
		return "", err
	}
	if view != "ready" {
		return "", ErrNotReady
	}
	if n < 0 || n >= pages {
		return "", ErrPageNotFound
	}
	dir, err := s.madeView(ctx, volumeID)
	if err != nil {
		return "", err
	}
	p := comic.PagePath(dir, n)
	if _, err := os.Stat(p); err != nil {
		return "", ErrPageNotFound
	}
	return p, nil
}

// SaveProgress records that userID has the volume open at page, from 0; the
// last page, or finished, marks it read.
func (s *Service) SaveProgress(ctx context.Context, userID, volumeID int64, page int, finished bool) error {
	var pages int
	err := s.db.QueryRowContext(ctx, `SELECT pages FROM manga_volumes WHERE id = ? AND view = 'ready'`, volumeID).Scan(&pages)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrVolumeNotFound
	}
	if err != nil {
		return err
	}
	page = max(0, min(page, pages-1))
	finished = finished || page == pages-1
	_, err = s.db.ExecContext(ctx, `INSERT INTO manga_progress (user_id, volume_id, page, finished, updated_at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (user_id, volume_id) DO UPDATE SET page = excluded.page,
			-- Going back to an earlier page of a read volume keeps it read.
			finished = manga_progress.finished OR excluded.finished, updated_at = excluded.updated_at`,
		userID, volumeID, page, finished, time.Now().UnixMilli())
	return err
}

// SetRead marks a volume read or unread for userID.
func (s *Service) SetRead(ctx context.Context, userID, volumeID int64, read bool) error {
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM manga_volumes WHERE id = ?)`, volumeID).
		Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrVolumeNotFound
	}
	if !read {
		_, err := s.db.ExecContext(ctx, `DELETE FROM manga_progress WHERE user_id = ? AND volume_id = ?`, userID, volumeID)
		return err
	}
	// At its last page, as reading it to the end leaves it: not read again part way.
	_, err := s.db.ExecContext(ctx, `INSERT INTO manga_progress (user_id, volume_id, page, finished, updated_at)
		SELECT ?, id, max(pages - 1, 0), 1, ? FROM manga_volumes WHERE id = ?
		ON CONFLICT (user_id, volume_id) DO UPDATE SET page = excluded.page, finished = 1, updated_at = excluded.updated_at`,
		userID, time.Now().UnixMilli(), volumeID)
	return err
}

// CoverFile returns the series' cover.
func (s *Service) CoverFile(ctx context.Context, id int64) (string, error) {
	var has bool
	err := s.db.QueryRowContext(ctx, `SELECT has_cover FROM manga WHERE id = ?`, id).Scan(&has)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !has) {
		return "", ErrSeriesNotFound
	}
	if err != nil {
		return "", err
	}
	return s.coverPath(id), nil
}

// R18 reports whether a series, or the series of a volume, is marked R18.
func (s *Service) R18(ctx context.Context, mangaID, volumeID int64) (bool, error) {
	var r18 bool
	var err error
	if volumeID != 0 {
		err = s.db.QueryRowContext(ctx, `SELECT m.r18 FROM manga_volumes v JOIN manga m ON m.id = v.manga_id
			WHERE v.id = ?`, volumeID).Scan(&r18)
	} else {
		err = s.db.QueryRowContext(ctx, `SELECT r18 FROM manga WHERE id = ?`, mangaID).Scan(&r18)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil // not found later, as for anyone
	}
	return r18, err
}

// Find returns up to limit series with a volume to read whose title,
// original title or authors contain q, as textfold compares them; those
// marked R18 only if r18.
func (s *Service) Find(ctx context.Context, q string, limit int, r18 bool) ([]Card, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+cardColumns+`, m.original_title FROM manga m
		WHERE `+readable+` AND `+shown+` ORDER BY m.updated_at DESC`, r18)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Card{}
	for rows.Next() && len(out) < limit {
		var c Card
		var original string
		if err := rows.Scan(&c.ID, &c.Title, &c.Authors, &c.HasCover, &c.CoverAt, &c.Volumes, &c.R18, &c.AddedAt, &original); err != nil {
			return nil, err
		}
		if textfold.Contains(c.Title, q) || textfold.Contains(original, q) || textfold.Contains(c.Authors, q) {
			out = append(out, c)
		}
	}
	return out, rows.Err()
}

// SeriesOf returns the series a volume belongs to.
func (s *Service) SeriesOf(ctx context.Context, volumeID int64) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT manga_id FROM manga_volumes WHERE id = ?`, volumeID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrVolumeNotFound
	}
	return id, err
}
