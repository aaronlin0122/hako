// Package resources is the resource area: software, e-books, music and other
// files that the admin publishes and friends upload for review.
//
// A resource's files live in one folder under the library root. While it is
// a draft, waiting for review or rejected, that folder is
// .hako/uploads/<id>; once published it is <分類>/<名稱>. Both are on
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
)

// Errors shown to the user.
var (
	ErrNotFound           = apperr.New(apperr.NotFound, "resource_not_found")
	ErrFileNotFound       = apperr.New(apperr.NotFound, "resource_file_not_found")
	ErrForbidden          = apperr.New(apperr.Forbidden, "resource_forbidden")
	ErrCannotUse          = apperr.New(apperr.Forbidden, "cannot_use_resources")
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
	ErrMangaUpload        = apperr.New(apperr.Conflict, "manga_upload")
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

// Dir is the category's folder under the library root.
func (c Category) Dir() string {
	switch c {
	case Software:
		return library.SoftwareDir
	case Book:
		return library.BookDir
	case Music:
		return library.MusicDir
	case Other:
		return library.OtherDir
	}
	return ""
}

// Valid reports whether c is one of Categories.
func (c Category) Valid() bool { return c.Dir() != "" }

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
	R18          bool
	// Manga marks a friend's manga upload: the admin imports it into the
	// manga library instead of publishing it, and its category means
	// nothing.
	Manga bool
	// Public: it has a lasting link anyone with the address opens.
	Public bool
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
	// roomMu makes the quota check and the start it lets through one step,
	// so uploads started together cannot each fit in the same room.
	roomMu sync.Mutex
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
	(SELECT COUNT(*) FROM resource_files f WHERE f.resource_id = r.id), r.r18, r.manga,
	EXISTS (SELECT 1 FROM share_links l WHERE l.target_kind = 'resource' AND l.target_id = r.id AND l.public = 1
		AND l.revoked_at IS NULL)
	FROM resources r JOIN users u ON u.id = r.created_by`

func scanResource(r interface{ Scan(...any) error }) (*Resource, error) {
	var (
		res                 Resource
		created, updated    int64
		published, reviewed sql.NullInt64
	)
	if err := r.Scan(&res.ID, &res.Title, &res.Category, &res.Description, &res.Status, &res.folder, &res.HasCover,
		&res.CreatedBy, &res.CreatorName, &res.Note, &res.RejectReason, &created, &updated, &published, &reviewed,
		&res.Downloads, &res.SizeBytes, &res.FileCount, &res.R18, &res.Manga, &res.Public); err != nil {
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

// canView: the admin at home sees it in any state, the uploader until it is
// published, and then everyone let into the resource area, if it is marked
// R18 only those who may see that: an uploader the admin later shuts out of
// either is shut out of their own uploads too.
func canView(u *auth.User, r *Resource) bool {
	return u.Manages() || ownUnpublished(u, r) ||
		(r.Status == Published && u.Can(auth.KindResources, auth.AccessView) && !hidden(u, r))
}

// ownUnpublished: r is u's upload, not yet published.
func ownUnpublished(u *auth.User, r *Resource) bool {
	return u.ID == r.CreatedBy && r.Status != Published
}

// hidden: r is marked R18 and u may not see that; it is not there for them.
func hidden(u *auth.User, r *Resource) bool { return r.R18 && !u.SeesR18() }

// shown keeps resources marked R18 out unless the first parameter, whether
// the viewer may see them, is true.
const shown = `(? OR r.r18 = 0)`

// CanDownload reports whether u may have r's files, not just see them on
// the page: the admin, the uploader until it is published, and friends let
// download resources.
func CanDownload(u *auth.User, r *Resource) bool {
	return u.IsAdmin() || ownUnpublished(u, r) || u.Can(auth.KindResources, auth.AccessDownload)
}

// CanEdit reports whether u may change r: the admin at home anything, the
// uploader only a draft. What waits for review stays as the admin saw it.
func CanEdit(u *auth.User, r *Resource) bool {
	return u.Manages() || (u.ID == r.CreatedBy && r.Status == Draft)
}

// CanDelete reports whether u may take r away: the admin at home anything,
// the uploader until it is published, which also withdraws it from review.
func CanDelete(u *auth.User, r *Resource) bool { return u.Manages() || ownUnpublished(u, r) }

// CanShare reports whether u may make share links to r once it is
// published: the admin at home, or the uploader while let make links and
// still let see it and download it, as a resource's links always let their
// guests download.
func CanShare(u *auth.User, r *Resource) bool {
	return r.Status == Published && (u.Manages() ||
		(u.ID == r.CreatedBy && u.CanShare && canView(u, r) && u.Can(auth.KindResources, auth.AccessDownload)))
}

func (s *Service) viewable(ctx context.Context, u *auth.User, id int64) (*Resource, error) {
	r, err := s.byID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !canView(u, r) {
		if r.Status == Published && !hidden(u, r) {
			return nil, ErrCannotUse
		}
		return nil, ErrNotFound
	}
	return r, nil
}

func (s *Service) editable(ctx context.Context, u *auth.User, id int64) (*Resource, error) {
	r, err := s.viewable(ctx, u, id)
	if err != nil {
		return nil, err
	}
	switch {
	case CanEdit(u, r):
		return r, nil
	case ownUnpublished(u, r):
		return nil, ErrNotDraft
	}
	return nil, ErrForbidden
}

// Mine returns the viewer's own resources, newest first, and how much of
// their upload quota they use.
func (s *Service) Mine(ctx context.Context, u *auth.User) ([]Resource, int64, error) {
	list, err := s.query(ctx, `WHERE r.created_by = ? ORDER BY r.updated_at DESC, r.id DESC`, u.ID)
	if err != nil {
		return nil, 0, err
	}
	used, err := s.UsedBytes(ctx, u.ID)
	return list, used, err
}

// UsedBytes counts what a user uploaded that is not rejected, what they
// deleted that is still in the trash, and the whole size of each upload
// still under way, less the file it replaces: rejected uploads are deleted
// soon and do not hold up new ones, but deleting cannot make room faster
// than the trash empties.
func (s *Service) UsedBytes(ctx context.Context, userID int64) (int64, error) {
	var used int64
	err := s.db.QueryRowContext(ctx, `SELECT
		(SELECT COALESCE(SUM(f.size_bytes), 0) FROM resource_files f
			JOIN resources r ON r.id = f.resource_id
			WHERE r.created_by = ? AND r.status != 'rejected' AND f.storage = 'upload')
		+ (SELECT COALESCE(SUM(size_bytes), 0) FROM upload_trash WHERE user_id = ?)
		+ (SELECT COALESCE(SUM(MAX(0, u.size_bytes - COALESCE((SELECT f.size_bytes FROM resource_files f
			WHERE f.resource_id = u.resource_id AND fold(f.name) = fold(u.name) AND f.storage = 'upload'), 0))), 0)
			FROM uploads u WHERE u.user_id = ?)`, userID, userID, userID).Scan(&used)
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

// Find returns a resource u may see without its files, for what serves one
// file of it, or its cover: a picture book holds thousands, and its grid
// asks for each.
func (s *Service) Find(ctx context.Context, u *auth.User, id int64) (*Resource, error) {
	return s.viewable(ctx, u, id)
}

// FilePath returns where one of a resource's files is on this computer,
// from its files when they were loaded and otherwise from the database.
// The caller has already checked that the resource may be seen.
func (s *Service) FilePath(ctx context.Context, r *Resource, fileID int64) (string, *File, error) {
	root, err := s.root(ctx)
	if err != nil {
		return "", nil, err
	}
	if r.Files == nil {
		var (
			f     File
			added int64
		)
		err := s.db.QueryRowContext(ctx, `SELECT id, name, size_bytes, added_at FROM resource_files
			WHERE id = ? AND resource_id = ?`, fileID, r.ID).Scan(&f.ID, &f.Name, &f.Size, &added)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil, ErrFileNotFound
		}
		if err != nil {
			return "", nil, err
		}
		f.AddedAt = time.Unix(added, 0)
		return abs(root, r.folder+"/"+f.Name), &f, nil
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
// small already, unreadable or transparent is kept as it is.
func (s *Service) SmallCoverFile(ctx context.Context, r *Resource) (string, error) {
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
	// One that stays as it is is kept as the small one too, so it is not
	// decoded again for every card.
	scaled, ok := picture.Shrink(ctx, data, smallCoverWidth, 200<<10)
	if ctx.Err() != nil {
		return full, nil // the one asking went: made at a later request
	}
	if !ok {
		scaled = data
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
	R18         bool
	// Manga makes it a manga upload; it is read only when the upload
	// starts.
	Manga bool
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
