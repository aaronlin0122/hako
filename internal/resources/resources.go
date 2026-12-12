// Package resources is the resource area: software, e-books, music and other
// files that the admin publishes and friends upload for review.
//
// A resource's files live in one folder under the library root. While it is
// a draft, waiting for review or rejected, that folder is
// .hako/uploads/<id>; once published it is files/<分類>/<名稱>. Both are on
// the library's volume, so publishing is a rename.
package resources

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/atomicfile"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/picture"
	"github.com/aaronlin0122/hako/internal/share"
	"github.com/aaronlin0122/hako/internal/textfold"
)

// Errors shown to the user.
var (
	ErrNotFound           = apperr.New(apperr.NotFound, "resource_not_found")
	ErrFileNotFound       = apperr.New(apperr.NotFound, "resource_file_not_found")
	ErrForbidden          = apperr.New(apperr.Forbidden, "resource_forbidden")
	ErrCannotUpload       = apperr.New(apperr.Forbidden, "cannot_upload")
	ErrInvalidTitle       = apperr.New(apperr.Invalid, "invalid_resource_title")
	ErrInvalidCategory    = apperr.New(apperr.Invalid, "invalid_category")
	ErrDescriptionTooLong = apperr.New(apperr.Invalid, "description_too_long")
	ErrNoteTooLong        = apperr.New(apperr.Invalid, "upload_note_too_long")
	ErrReasonTooLong      = apperr.New(apperr.Invalid, "reason_too_long")
	ErrInvalidFileName    = apperr.New(apperr.Invalid, "invalid_file_name")
	ErrQuotaExceeded      = apperr.New(apperr.TooLarge, "quota_exceeded")
	ErrIncomplete         = apperr.New(apperr.Incomplete, "upload_incomplete")
	ErrNotDraft           = apperr.New(apperr.Conflict, "not_draft")
	ErrNoFiles            = apperr.New(apperr.Conflict, "no_files")
	ErrNotPending         = apperr.New(apperr.Conflict, "not_pending")
	ErrCannotUndo         = apperr.New(apperr.Conflict, "cannot_undo")
	ErrBadCover           = apperr.New(apperr.Invalid, "bad_cover")
	ErrSourceNotAbsolute  = apperr.New(apperr.Invalid, "resource_source_not_absolute")
)

// Category groups resources on the card wall.
type Category string

// The four categories, in the order the card wall shows them.
const (
	Software Category = "software"
	Book     Category = "book"
	Music    Category = "music"
	Other    Category = "other"
)

// Categories lists every category in display order.
var Categories = []Category{Software, Book, Music, Other}

// Label is the category's name, also its folder under files.
func (c Category) Label() string {
	switch c {
	case Software:
		return "軟體"
	case Book:
		return "電子書"
	case Music:
		return "音樂"
	case Other:
		return "其他"
	}
	return ""
}

// Valid reports whether c is one of Categories.
func (c Category) Valid() bool { return c.Label() != "" }

// Status is where a resource is in its life.
type Status string

// Statuses.
const (
	Draft     Status = "draft"
	Pending   Status = "pending"
	Published Status = "published"
	Rejected  Status = "rejected"
)

// Resource is one entry in the resource area.
type Resource struct {
	ID           int64
	Title        string
	Category     Category
	Description  string
	Status       Status
	HasCover     bool
	CreatedBy    int64
	CreatorName  string
	Note         string
	RejectReason string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	PublishedAt  *time.Time
	ReviewedAt   *time.Time
	SizeBytes    int64
	FileCount    int
	Downloads    int64
	// Files is filled in by Get only.
	Files []File
	// MatchedFile is set by a search that found the resource by the name
	// of one of its files, and not by its title or description.
	MatchedFile string

	folder string
}

// File is one file of a resource.
type File struct {
	ID      int64
	Name    string
	Size    int64
	AddedAt time.Time
}

// Options are the services a Service needs.
type Options struct {
	Library  *library.Service
	Jobs     *jobs.Runner
	Shares   *share.Service
	CoverDir string
}

// Service implements the resource area.
type Service struct {
	db       *sql.DB
	lib      *library.Service
	jobs     *jobs.Runner
	shares   *share.Service
	coverDir string
	now      func() time.Time

	// moveMu keeps folder renames from racing each other.
	moveMu sync.Mutex
	// writing holds the uploads a request is writing to, under uploadMu.
	uploadMu sync.Mutex
	writing  map[int64]bool
	// thumbing holds a place for each picture being scaled (Thumbnail).
	thumbing chan struct{}
}

// NewService returns a Service and registers its background jobs.
func NewService(db *sql.DB, opts Options) *Service {
	s := &Service{db: db, lib: opts.Library, jobs: opts.Jobs, shares: opts.Shares, coverDir: opts.CoverDir, now: time.Now,
		thumbing: make(chan struct{}, thumbsAtOnce)}
	s.jobs.Handle(importJobKind, s.runImport)
	return s
}

// root is the library root.
func (s *Service) root(ctx context.Context) (string, error) {
	st, err := s.lib.Status(ctx)
	if err != nil {
		return "", err
	}
	if !st.Configured {
		return "", library.ErrNotSet
	}
	return st.Root, nil
}

// abs turns a folder or file path stored relative to the root into a path
// on this computer.
func abs(root, rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }

const resourceSelect = `SELECT r.id, r.title, r.category, r.description, r.status, r.folder, r.has_cover,
	r.created_by, u.display_name, r.note, r.reject_reason, r.created_at, r.updated_at, r.published_at, r.reviewed_at,
	r.downloads, COALESCE((SELECT SUM(f.size_bytes) FROM resource_files f WHERE f.resource_id = r.id), 0),
	(SELECT COUNT(*) FROM resource_files f WHERE f.resource_id = r.id)
	FROM resources r JOIN users u ON u.id = r.created_by`

func scanResource(r interface{ Scan(...any) error }) (*Resource, error) {
	var (
		res                 Resource
		created, updated    int64
		published, reviewed sql.NullInt64
	)
	if err := r.Scan(&res.ID, &res.Title, &res.Category, &res.Description, &res.Status, &res.folder, &res.HasCover,
		&res.CreatedBy, &res.CreatorName, &res.Note, &res.RejectReason, &created, &updated, &published, &reviewed,
		&res.Downloads, &res.SizeBytes, &res.FileCount); err != nil {
		return nil, err
	}
	res.CreatedAt = time.Unix(created, 0)
	res.UpdatedAt = time.Unix(updated, 0)
	res.PublishedAt = unixPtr(published)
	res.ReviewedAt = unixPtr(reviewed)
	return &res, nil
}

// CountDownload adds one to the resource's download count.
func (s *Service) CountDownload(ctx context.Context, id int64) {
	if _, err := s.db.ExecContext(ctx, `UPDATE resources SET downloads = downloads + 1 WHERE id = ?`, id); err != nil {
		slog.Warn("download not counted", "resource", id, "err", err)
	}
}

func unixPtr(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := time.Unix(v.Int64, 0)
	return &t
}

func (s *Service) query(ctx context.Context, where string, args ...any) ([]Resource, error) {
	rows, err := s.db.QueryContext(ctx, resourceSelect+" "+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Resource{}
	for rows.Next() {
		r, err := scanResource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

func (s *Service) byID(ctx context.Context, id int64) (*Resource, error) {
	r, err := scanResource(s.db.QueryRowContext(ctx, resourceSelect+` WHERE r.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

func (s *Service) files(ctx context.Context, id int64) ([]File, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, size_bytes, added_at FROM resource_files
		WHERE resource_id = ?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []File{}
	for rows.Next() {
		var (
			f     File
			added int64
		)
		if err := rows.Scan(&f.ID, &f.Name, &f.Size, &added); err != nil {
			return nil, err
		}
		f.AddedAt = time.Unix(added, 0)
		out = append(out, f)
	}
	// As a file manager lists them, on the page and in the ZIP: 第2話 before 第10話.
	slices.SortFunc(out, func(a, b File) int { return library.NaturalCompare(a.Name, b.Name) })
	return out, rows.Err()
}

// canView: everyone signed in sees published resources; the rest only the
// admin and the uploader.
func canView(u *auth.User, r *Resource) bool {
	return r.Status == Published || u.IsAdmin() || u.ID == r.CreatedBy
}

// canEdit: the admin edits anything; the uploader until it is published.
func canEdit(u *auth.User, r *Resource) bool {
	return u.IsAdmin() || (u.ID == r.CreatedBy && r.Status != Published)
}

// CanShare reports whether u may make share links to r: the admin, or the
// uploader once it is published.
func CanShare(u *auth.User, r *Resource) bool {
	return r.Status == Published && (u.IsAdmin() || u.ID == r.CreatedBy)
}

func (s *Service) viewable(ctx context.Context, u *auth.User, id int64) (*Resource, error) {
	r, err := s.byID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !canView(u, r) {
		return nil, ErrNotFound
	}
	return r, nil
}

func (s *Service) editable(ctx context.Context, u *auth.User, id int64) (*Resource, error) {
	r, err := s.viewable(ctx, u, id)
	if err != nil {
		return nil, err
	}
	if !canEdit(u, r) {
		return nil, ErrForbidden
	}
	return r, nil
}

// Wall is what the card wall shows.
type Wall struct {
	Resources []Resource
	// Counts holds the number of published resources per category.
	Counts map[Category]int
	// MyPending is how many of the viewer's uploads wait for review.
	MyPending int
}

// List returns published resources in category (all when empty), in
// sort's order, and with q those whose title, description or a file's name
// contains it, as textfold compares them: by title or description first.
func (s *Service) List(ctx context.Context, u *auth.User, category Category, q string, sort Sort) (*Wall, error) {
	where := `WHERE r.status = 'published'`
	var args []any
	if category != "" {
		where += ` AND r.category = ?`
		args = append(args, category)
	}
	order, ok := sortOrders[sort]
	if !ok {
		order = sortOrders[SortNewest]
	}
	list, err := s.query(ctx, where+` ORDER BY `+order, args...)
	if err != nil {
		return nil, err
	}
	if list, err = s.matching(ctx, list, q, len(list)); err != nil {
		return nil, err
	}
	w := &Wall{Resources: list, Counts: map[Category]int{}}
	rows, err := s.db.QueryContext(ctx, `SELECT category, COUNT(*) FROM resources WHERE status = 'published' GROUP BY category`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			c Category
			n int
		)
		if err := rows.Scan(&c, &n); err != nil {
			return nil, err
		}
		w.Counts[c] = n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM resources WHERE created_by = ? AND status = 'pending'`, u.ID).
		Scan(&w.MyPending)
	return w, err
}

// Search finds up to limit published resources whose title, description
// or a file name contains q, newest first, those named for it before those
// holding a file named for it.
func (s *Service) Search(ctx context.Context, q string, limit int) ([]Resource, error) {
	list, err := s.query(ctx, `WHERE r.status = 'published' ORDER BY r.published_at DESC, r.id DESC`)
	if err != nil {
		return nil, err
	}
	return s.matching(ctx, list, q, limit)
}

// Sort is the order of the card wall.
type Sort string

// Orders of the card wall.
const (
	SortNewest  Sort = "newest"
	SortPopular Sort = "popular"
	SortTitle   Sort = "title"
)

var sortOrders = map[Sort]string{
	SortNewest:  `r.published_at DESC, r.id DESC`,
	SortPopular: `r.downloads DESC, r.published_at DESC, r.id DESC`,
	SortTitle:   `r.title COLLATE NOCASE, r.id`,
}

// matching keeps up to limit published resources whose title, description
// or a file name contains q, as textfold compares them; a blank q keeps
// them all. A song is found by its name inside an album.
func (s *Service) matching(ctx context.Context, list []Resource, q string, limit int) ([]Resource, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return list[:min(limit, len(list))], nil
	}
	// Those named for it first, then those holding a file named for it:
	// "01" or "flac" is in many file names, and should not crowd them out.
	var named, holding []Resource
	for _, r := range list {
		if textfold.Contains(r.Title, q) || textfold.Contains(r.Description, q) {
			named = append(named, r)
		} else {
			holding = append(holding, r)
		}
	}
	if len(named) >= limit || len(holding) == 0 {
		return named[:min(limit, len(named))], nil
	}
	names, err := s.publishedFileNames(ctx)
	if err != nil {
		return nil, err
	}
	out := named
	for _, r := range holding {
		if len(out) == limit {
			break
		}
		for _, name := range names[r.ID] {
			if textfold.Contains(name, q) {
				r.MatchedFile = name
				out = append(out, r)
				break
			}
		}
	}
	return out, nil
}

// publishedFileNames lists the file names of every published resource, in
// list order, by resource.
func (s *Service) publishedFileNames(ctx context.Context) (map[int64][]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT f.resource_id, f.name FROM resource_files f
		JOIN resources r ON r.id = f.resource_id WHERE r.status = 'published'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[int64][]string{}
	for rows.Next() {
		var (
			id   int64
			name string
		)
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		names[id] = append(names[id], name)
	}
	for _, list := range names {
		slices.SortFunc(list, library.NaturalCompare)
	}
	return names, rows.Err()
}

// Mine returns the viewer's own resources, newest first, and how much of
// their upload quota they use.
func (s *Service) Mine(ctx context.Context, u *auth.User) ([]Resource, int64, error) {
	list, err := s.query(ctx, `WHERE r.created_by = ? ORDER BY r.updated_at DESC, r.id DESC`, u.ID)
	if err != nil {
		return nil, 0, err
	}
	used, err := s.usedBytes(ctx, u.ID)
	return list, used, err
}

// usedBytes counts what a user uploaded that is not rejected: rejected
// uploads are deleted soon and do not hold up new ones.
func (s *Service) usedBytes(ctx context.Context, userID int64) (int64, error) {
	var used int64
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(f.size_bytes), 0) FROM resource_files f
		JOIN resources r ON r.id = f.resource_id
		WHERE r.created_by = ? AND r.status != 'rejected' AND f.storage = 'upload'`, userID).Scan(&used)
	return used, err
}

// Get returns a resource with its files.
func (s *Service) Get(ctx context.Context, u *auth.User, id int64) (*Resource, error) {
	r, err := s.viewable(ctx, u, id)
	if err != nil {
		return nil, err
	}
	r.Files, err = s.files(ctx, id)
	return r, err
}

// Published returns a published resource with its files, for share links.
func (s *Service) Published(ctx context.Context, id int64) (*Resource, error) {
	r, err := s.byID(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.Status != Published {
		return nil, ErrNotFound
	}
	r.Files, err = s.files(ctx, id)
	return r, err
}

// FilePath returns where one of a resource's files is on this computer.
// The caller has already checked that the resource may be seen.
func (s *Service) FilePath(ctx context.Context, r *Resource, fileID int64) (string, *File, error) {
	root, err := s.root(ctx)
	if err != nil {
		return "", nil, err
	}
	for i := range r.Files {
		if f := &r.Files[i]; f.ID == fileID {
			return abs(root, r.folder+"/"+f.Name), f, nil
		}
	}
	return "", nil, ErrFileNotFound
}

// CoverFile returns the resource's cover image.
func (s *Service) CoverFile(r *Resource) (string, error) {
	if !r.HasCover {
		return "", ErrFileNotFound
	}
	return s.coverPath(r.ID), nil
}

// smallCoverWidth fits the widest card at twice its size.
const smallCoverWidth = 600

// SmallCoverFile returns the resource's cover scaled down for its card,
// made from the cover the first time and whenever that changes. A cover
// small already, unreadable or transparent is returned as it is.
func (s *Service) SmallCoverFile(r *Resource) (string, error) {
	full, err := s.CoverFile(r)
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(full)
	if err != nil {
		return "", ErrFileNotFound
	}
	small := s.smallCoverPath(r.ID)
	if si, err := os.Stat(small); err == nil && !si.ModTime().Before(fi.ModTime()) {
		return small, nil
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return "", err
	}
	scaled, ok := picture.Shrink(data, smallCoverWidth, 200<<10)
	if !ok {
		return full, nil
	}
	// On Windows the old small cover cannot be replaced while someone is
	// fetching it; the full one serves until a later request can.
	if err := atomicfile.Write(small, scaled); err != nil {
		slog.Warn("small cover not written", "resource", r.ID, "err", err)
		return full, nil
	}
	return small, nil
}

// Details are what the uploader fills in.
type Details struct {
	Title       string
	Category    Category
	Description string
	Note        string
}

func (d *Details) clean() error {
	d.Title = strings.TrimSpace(d.Title)
	d.Description = strings.TrimSpace(d.Description)
	d.Note = strings.TrimSpace(d.Note)
	switch n := utf8.RuneCountInString(d.Title); {
	case n == 0 || n > 100:
		return ErrInvalidTitle
	case !d.Category.Valid():
		return ErrInvalidCategory
	case utf8.RuneCountInString(d.Description) > 5000:
		return ErrDescriptionTooLong
	case utf8.RuneCountInString(d.Note) > 200:
		return ErrNoteTooLong
	}
	return nil
}
