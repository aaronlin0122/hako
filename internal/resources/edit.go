package resources

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/atomicfile"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/picture"
	"github.com/aaronlin0122/hako/internal/place"
	"github.com/aaronlin0122/hako/internal/secret"
	"github.com/aaronlin0122/hako/internal/share"
)

// Folders under the library root that hako keeps for itself.
const (
	uploadsFolder = ".hako/uploads"
	partialFolder = ".hako/partial"
)

// spaceReserve is left free on the library's volume after an upload.
const spaceReserve = 512 << 20

// maxCoverBytes is the largest cover image accepted.
const maxCoverBytes = 10 << 20

// A cover wider than coverWidth, or larger than coverKeepBytes, is stored
// scaled down to that width: twice the widest the pages show it.
const (
	coverWidth     = 1200
	coverKeepBytes = 1 << 20
)

func stagingFolder(id int64) string { return uploadsFolder + "/" + strconv.FormatInt(id, 10) }

// mayUpload: a friend uploads while the admin lets them, and manga only
// while they may read it. Taking that away also stops drafts under way.
func mayUpload(u *auth.User, manga bool) error {
	if u.IsAdmin() {
		return nil
	}
	if !u.CanUpload || manga && !u.Can(auth.KindManga, auth.AccessView) {
		return ErrCannotUpload
	}
	return nil
}

// Limits on a friend's uploads beyond the quota's bytes: files in one
// resource, and drafts and resources waiting for review.
const (
	maxFiles = 10000
	maxOpen  = 20
)

// ErrTooManyOpen: a friend has maxOpen drafts and resources waiting for
// review already.
var ErrTooManyOpen = apperr.New(apperr.Conflict, "resource_too_many_open").With("max", maxOpen)

// Create starts a draft that files can then be uploaded to.
func (s *Service) Create(ctx context.Context, u *auth.User, d Details) (*Resource, error) {
	if err := mayUpload(u, d.Manga); err != nil {
		return nil, err
	}
	if d.Manga {
		d.Category = Book
	}
	if err := d.clean(); err != nil {
		return nil, err
	}
	if _, err := s.root(ctx); err != nil {
		return nil, err
	}
	if !u.IsAdmin() {
		var open int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM resources WHERE created_by = ? AND status IN (?, ?)`,
			u.ID, Draft, Pending).Scan(&open); err != nil {
			return nil, err
		}
		if open >= maxOpen {
			return nil, ErrTooManyOpen
		}
	}
	id, err := s.insert(ctx, u.ID, d, Draft, "")
	if err != nil {
		return nil, err
	}
	return s.byID(ctx, id)
}

// insert adds a resource row. An empty folder means the staging folder,
// which needs the id.
func (s *Service) insert(ctx context.Context, userID int64, d Details, status Status, folder string) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	placeholder, _, err := secret.NewToken()
	if err != nil {
		return 0, err
	}
	now := s.now().Unix()
	var published sql.NullInt64
	if status == Published {
		published = sql.NullInt64{Int64: now, Valid: true}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO resources
		(title, category, description, status, folder, created_by, note, created_at, updated_at, published_at, r18, manga)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.Title, d.Category, d.Description, status, placeholder, userID, d.Note, now, now, published, d.R18, d.Manga)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if folder == "" {
		folder = stagingFolder(id)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE resources SET folder = ? WHERE id = ?`, folder, id); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// Update changes what the uploader filled in. A published resource whose
// name or category changes moves to its new folder.
func (s *Service) Update(ctx context.Context, u *auth.User, id int64, d Details) (*Resource, error) {
	// Read and changed under moveMu: a review, an undo or another edit
	// between would leave the row naming a folder its files are not in.
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	r, err := s.editable(ctx, u, id)
	if err != nil {
		return nil, err
	}
	if r.Manga {
		d.Category = Book
	}
	if err := d.clean(); err != nil {
		return nil, err
	}
	if r.Status == Published && (d.Title != r.Title || d.Category != r.Category) {
		// An import still placing files would go on putting them in the
		// old folder.
		if err := s.jobs.Idle(ctx, importJobKind, "resourceId", id); err != nil {
			return nil, err
		}
		root, err := s.root(ctx)
		if err != nil {
			return nil, err
		}
		folder, err := s.publishedFolder(ctx, root, d.Category, d.Title, r.ID)
		if err != nil {
			return nil, err
		}
		if err := s.moveFolder(ctx, root, r, folder, nil); err != nil {
			return nil, err
		}
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE resources SET title = ?, category = ?, description = ?, note = ?,
		r18 = ?, updated_at = ? WHERE id = ?`, d.Title, d.Category, d.Description, d.Note, d.R18, s.now().Unix(), id); err != nil {
		return nil, err
	}
	return s.byID(ctx, id)
}

// SetPublic makes a published resource public, giving it a lasting link
// that anyone with the address opens, or private again, which stops that
// link. Only the admin decides. Its visitors still say they are adults
// before what is marked R18 opens.
// It returns the public link, nil once private.
func (s *Service) SetPublic(ctx context.Context, u *auth.User, id int64, public bool) (*share.Link, error) {
	if !u.IsAdmin() {
		return nil, ErrForbidden
	}
	r, err := s.byID(ctx, id)
	if err != nil {
		return nil, err
	}
	t := share.Target{Kind: share.KindResource, ID: r.ID}
	if !public {
		return nil, s.shares.MakePrivate(ctx, t)
	}
	if !CanShare(u, r) {
		return nil, ErrForbidden
	}
	return s.shares.MakePublic(ctx, u.ID, t, true)
}

// Delete takes a resource away. Its folder goes to the trash under the
// library root for 30 days, and its share links stop working.
func (s *Service) Delete(ctx context.Context, u *auth.User, id int64) error {
	r, err := s.viewable(ctx, u, id)
	if err != nil {
		return err
	}
	if !CanDelete(u, r) {
		return ErrForbidden
	}
	// An import still placing files would put them back in the folder.
	if err := s.jobs.Idle(ctx, importJobKind, "resourceId", id); err != nil {
		return err
	}
	return s.remove(ctx, id, true, func(r *Resource) error {
		if !CanDelete(u, r) {
			return ErrForbidden // approved since
		}
		return nil
	})
}

// errChanged is a resource's answer to still when it is no longer what
// was read before moveMu.
var errChanged = errors.New("resource changed since it was read")

// remove deletes the resource id once still, given it as it stands with
// moveMu held, allows it: read before, it may have been approved, submitted
// or moved since.
func (s *Service) remove(ctx context.Context, id int64, toTrash bool, still func(*Resource) error) error {
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	r, err := s.byID(ctx, id)
	if err != nil {
		return err
	}
	if err := still(r); err != nil {
		return err
	}
	root, err := s.root(ctx)
	if err != nil {
		return err
	}
	dir := abs(root, r.folder)
	if toTrash {
		uploaded, err := s.uploadedBytes(ctx, `resource_id = ?`, r.ID)
		if err != nil {
			return err
		}
		files, err := s.files(ctx, r.ID)
		if err != nil {
			return err
		}
		own := make([]string, len(files))
		for i, f := range files {
			own[i] = abs(root, r.folder+"/"+f.Name)
		}
		// Only the resource's files go: what the owner put in its folder
		// by hand stays where it is.
		trash := abs(root, library.TrashDir+"/"+strconv.FormatInt(s.now().Unix(), 10)+"-"+strconv.FormatInt(r.ID, 10))
		if err := library.TrashOwn(dir, own, trash); err != nil {
			return err
		}
		// What an import already moved out is not in the trash. A rejected
		// upload stopped counting when it was turned down.
		if r.Status != Rejected {
			if err := s.keepInQuota(ctx, r.CreatedBy, min(uploaded, diskSize(trash))); err != nil {
				return err
			}
		}
	} else if err := os.RemoveAll(dir); err != nil {
		return place.InUse(err)
	}
	// Its share links go with the row (migration 0037).
	if _, err := s.db.ExecContext(ctx, `DELETE FROM resources WHERE id = ?`, r.ID); err != nil {
		return err
	}
	// The resource is gone; a picture of it someone is still fetching
	// (Windows will not delete it then) is only left behind.
	for _, path := range []string{s.coverPath(r.ID), s.smallCoverPath(r.ID)} {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("cover not removed", "resource", r.ID, "err", err)
		}
	}
	if err := os.RemoveAll(s.thumbDir(r.ID)); err != nil {
		slog.Warn("thumbnails not removed", "resource", r.ID, "err", err)
	}
	return nil
}

// filesEditable: the uploader adds files to a draft; the admin at home also
// to a published resource.
func filesEditable(u *auth.User, r *Resource) error {
	if err := mayUpload(u, r.Manga); err != nil {
		return err
	}
	if r.Status == Draft || (u.Manages() && r.Status == Published) {
		return nil
	}
	return ErrNotDraft
}

// cleanName checks a '/'-separated path inside a resource folder and makes
// each part a safe Windows name.
func cleanName(name string) (string, error) {
	parts := strings.Split(strings.ReplaceAll(name, `\`, "/"), "/")
	if len(parts) > 8 || len(name) > 400 {
		return "", ErrInvalidFileName
	}
	for i, p := range parts {
		if p = strings.TrimSpace(p); p == "" || strings.HasPrefix(p, ".") {
			return "", ErrInvalidFileName
		}
		// What is left once control characters go may start with a dot too.
		p = place.SafeName(p)
		// Windows takes 255 UTF-16 units a name. A name like a copy still
		// being written would be cleaned up as one.
		if strings.HasPrefix(p, ".") || len(utf16.Encode([]rune(p))) > 255 ||
			strings.HasSuffix(strings.ToLower(p), place.PartSuffix) {
			return "", ErrInvalidFileName
		}
		parts[i] = p
	}
	return strings.Join(parts, "/"), nil
}

func (s *Service) recordFile(ctx context.Context, id int64, name string, size int64, storage, source string) (*File, error) {
	now := s.now().Unix()
	src := sql.NullString{String: source, Valid: source != ""}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO resource_files (resource_id, name, size_bytes, storage, source_path, added_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (resource_id, name) DO UPDATE SET size_bytes = excluded.size_bytes, storage = excluded.storage,
			source_path = excluded.source_path, added_at = excluded.added_at`,
		id, name, size, storage, src, now); err != nil {
		return nil, err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE resources SET updated_at = ? WHERE id = ?`, now, id); err != nil {
		return nil, err
	}
	f := &File{Name: name, Size: size}
	var added int64
	err := s.db.QueryRowContext(ctx, `SELECT id, added_at FROM resource_files WHERE resource_id = ? AND name = ?`, id, name).
		Scan(&f.ID, &added)
	f.AddedAt = time.Unix(added, 0)
	return f, err
}

// RemoveFile takes one file out of a resource. Like a deleted resource, the
// file goes to the trash under the library root for 30 days.
func (s *Service) RemoveFile(ctx context.Context, u *auth.User, id, fileID int64) error {
	r, err := s.editable(ctx, u, id)
	if err != nil {
		return err
	}
	if err := filesEditable(u, r); err != nil {
		return err
	}
	if r.Files, err = s.files(ctx, id); err != nil {
		return err
	}
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	p, f, err := s.FilePath(ctx, r, fileID)
	if err != nil {
		return err
	}
	root, err := s.root(ctx)
	if err != nil {
		return err
	}
	uploaded, err := s.uploadedBytes(ctx, `id = ?`, fileID)
	if err != nil {
		return err
	}
	trash := abs(root, fmt.Sprintf("%s/%d-%d-file-%d/%s", library.TrashDir, s.now().Unix(), id, fileID, path.Base(f.Name)))
	if err := os.MkdirAll(filepath.Dir(trash), 0o755); err != nil {
		return err
	}
	if err := os.Rename(p, trash); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return place.InUse(err)
	}
	if err := s.keepInQuota(ctx, r.CreatedBy, uploaded); err != nil {
		return err
	}
	for _, size := range sizes {
		for _, p := range []string{s.thumbPath(id, fileID, size), s.asIsPath(id, fileID, size)} {
			if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
				slog.Warn("thumbnail not removed", "resource", id, "file", fileID, "err", err)
			}
		}
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM resource_files WHERE id = ? AND resource_id = ?`, fileID, id)
	return err
}

// uploadedBytes sums the uploaded files among the resource files where.
func (s *Service) uploadedBytes(ctx context.Context, where string, args ...any) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(size_bytes), 0) FROM resource_files
		WHERE storage = 'upload' AND `+where, args...).Scan(&n)
	return n, err
}

// keepInQuota counts size bytes of a user's uploads, just put in the trash,
// against their quota until Cleanup empties the trash of them.
func (s *Service) keepInQuota(ctx context.Context, userID, size int64) error {
	if size <= 0 {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO upload_trash (user_id, size_bytes, deleted_at) VALUES (?, ?, ?)`,
		userID, size, s.now().Unix())
	return err
}

// diskSize is the size of the files in and under dir; what cannot be read
// counts nothing.
func diskSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

func (s *Service) coverPath(id int64) string {
	return filepath.Join(s.coverDir, strconv.FormatInt(id, 10))
}

// smallCoverPath is where the cover scaled down for cards is kept.
func (s *Service) smallCoverPath(id int64) string {
	return filepath.Join(s.coverDir, strconv.FormatInt(id, 10)+".small")
}

// coverTypes are the image types accepted as covers.
var coverTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}

// CoverType returns the content type of a stored cover.
func CoverType(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return "application/octet-stream"
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	return http.DetectContentType(head[:n])
}

// SetCover replaces the resource's cover with a JPEG, PNG or WebP image.
func (s *Service) SetCover(ctx context.Context, u *auth.User, id int64, body io.Reader) error {
	if _, err := s.editable(ctx, u, id); err != nil {
		return err
	}
	return s.saveCover(ctx, id, body, false)
}

// maxCoverPixels is the largest cover taken: a 16-megapixel photo.
const maxCoverPixels = 16_000_000

// saveCover stores body as resource id's cover, scaled down when large.
// With keep, a cover the resource already has stays: the pictures only stand
// in until someone chooses one.
func (s *Service) saveCover(ctx context.Context, id int64, body io.Reader, keep bool) error {
	data, err := io.ReadAll(io.LimitReader(body, maxCoverBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxCoverBytes || !coverTypes[http.DetectContentType(data)] {
		return ErrBadCover
	}
	// A cover kept as it is (transparent and narrow, say 600x80000) would
	// be decoded again for each card made from it.
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width*cfg.Height > maxCoverPixels {
		return ErrBadCover
	}
	// A phone photo is megabytes; the page shows it a few hundred pixels wide.
	if scaled, ok := picture.Shrink(ctx, data, coverWidth, coverKeepBytes); ok {
		data = scaled
	} else if err := ctx.Err(); err != nil {
		return err
	}
	if keep {
		var has bool
		if err := s.db.QueryRowContext(ctx, `SELECT has_cover FROM resources WHERE id = ?`, id).Scan(&has); err != nil || has {
			return err
		}
	}
	if err := atomicfile.Write(s.coverPath(id), data); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE resources SET has_cover = 1, updated_at = ? WHERE id = ?`, s.now().Unix(), id)
	return err
}

// coverExts are the picture names worth trying as a cover: the types covers
// take, so a folder of GIFs is not read through for nothing.
var coverExts = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true}

// coverTries is how many pictures coverFromPictures reads before it gives up
// on a folder whose pictures covers do not take.
const coverTries = 3

// coverFromPictures gives a resource without a cover its first picture as
// one, so an art book shows a page on its card. A picture too large or of a
// type covers do not take is passed over; the uploader can still choose
// another cover. It reads the resource afresh: during an import the admin
// may already have chosen one.
func (s *Service) coverFromPictures(ctx context.Context, id int64) {
	r, err := s.byID(ctx, id)
	if err != nil || r.HasCover {
		return
	}
	root, err := s.root(ctx)
	if err != nil {
		return
	}
	files, err := s.files(ctx, id)
	if err != nil {
		return
	}
	tries := 0
	for _, f := range files {
		if !coverExts[strings.ToLower(path.Ext(f.Name))] || f.Size > maxCoverBytes {
			continue
		}
		if tries == coverTries {
			return
		}
		tries++
		file, err := os.Open(abs(root, r.folder+"/"+f.Name))
		if err != nil {
			continue
		}
		err = s.saveCover(ctx, id, file, true)
		file.Close()
		if err == nil {
			return
		}
	}
}

// Submit finishes a draft. The admin's own resources are published at once;
// a friend's wait for review, as manga uploads always do: the admin imports
// them.
func (s *Service) Submit(ctx context.Context, u *auth.User, id int64) (*Resource, error) {
	r, err := s.editable(ctx, u, id)
	if err != nil {
		return nil, err
	}
	if err := mayUpload(u, r.Manga); err != nil {
		return nil, err
	}
	if r.Status != Draft {
		return nil, ErrNotDraft
	}
	if r.FileCount == 0 {
		return nil, ErrNoFiles
	}
	s.coverFromPictures(ctx, id)
	if u.IsAdmin() && !r.Manga {
		err = s.publish(ctx, r, nil)
	} else {
		err = s.markPending(ctx, id)
	}
	if err != nil {
		return nil, err
	}
	// Files still on their way can no longer arrive, now that the resource
	// takes no more: let go of their room.
	if err := s.dropUploads(ctx, id); err != nil {
		return nil, err
	}
	return s.byID(ctx, id)
}

// markPending sends a draft for review, under the lock a file arriving
// holds, so the file is either in before or refused after.
func (s *Service) markPending(ctx context.Context, id int64) error {
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	res, err := s.db.ExecContext(ctx, `UPDATE resources SET status = 'pending', updated_at = ? WHERE id = ? AND status = 'draft'`,
		s.now().Unix(), id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		err = ErrNotDraft
	}
	return err
}

// publishedFolder is <分類>/<名稱>, numbered when the name is taken.
func (s *Service) publishedFolder(ctx context.Context, root string, c Category, title string, id int64) (string, error) {
	base := path.Join(c.Dir(), place.SafeName(title))
	for i := 1; ; i++ {
		folder := base
		if i > 1 {
			folder = base + " (" + strconv.Itoa(i) + ")"
		}
		var other int64
		err := s.db.QueryRowContext(ctx, `SELECT id FROM resources WHERE fold(folder) = fold(?)`, folder).Scan(&other)
		if errors.Is(err, sql.ErrNoRows) {
			if _, err := os.Lstat(abs(root, folder)); errors.Is(err, fs.ErrNotExist) {
				return folder, nil
			}
			continue
		}
		if err != nil {
			return "", err
		}
		if other == id {
			return folder, nil
		}
	}
}

// moveFolder renames r's folder to folder and records it, together with
// the extra column changes in set. moveMu must be held.
func (s *Service) moveFolder(ctx context.Context, root string, r *Resource, folder string, set map[string]any) error {
	from, to := abs(root, r.folder), abs(root, folder)
	moved := false
	if r.folder != folder {
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		switch err := os.Rename(from, to); {
		case err == nil:
			moved = true
		case errors.Is(err, fs.ErrNotExist):
			// No file was ever written: nothing to move.
		default:
			return place.InUse(err)
		}
	}
	q := `UPDATE resources SET folder = ?, updated_at = ?`
	args := []any{folder, s.now().Unix()}
	for col, v := range set {
		q += ", " + col + " = ?"
		args = append(args, v)
	}
	if _, err := s.db.ExecContext(ctx, q+` WHERE id = ?`, append(args, r.ID)...); err != nil {
		if moved {
			_ = os.Rename(to, from)
		}
		return err
	}
	r.folder = folder
	return nil
}

// publish moves a resource into its category folder and shows it on the card wall.
// reviewer is set when the admin approved someone else's upload.
func (s *Service) publish(ctx context.Context, r *Resource, reviewer *auth.User) error {
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	root, err := s.root(ctx)
	if err != nil {
		return err
	}
	// A rejection made since r was read wins over this approval.
	if reviewer != nil {
		if _, err := s.pending(ctx, r.ID); err != nil {
			return err
		}
	}
	folder, err := s.publishedFolder(ctx, root, r.Category, r.Title, r.ID)
	if err != nil {
		return err
	}
	now := s.now().Unix()
	set := map[string]any{"status": Published, "published_at": now, "reject_reason": ""}
	if reviewer != nil {
		set["reviewed_by"], set["reviewed_at"] = reviewer.ID, now
	}
	return s.moveFolder(ctx, root, r, folder, set)
}
