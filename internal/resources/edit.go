package resources

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/disk"
	"github.com/aaronlin0122/hako/internal/place"
	"github.com/aaronlin0122/hako/internal/secret"
	"github.com/aaronlin0122/hako/internal/share"
)

// Folders under the library root that hako keeps for itself.
const (
	uploadsFolder = ".hako/uploads"
	trashFolder   = ".hako/trash"
)

// spaceReserve is left free on the library's volume after an upload.
const spaceReserve = 512 << 20

// maxCoverBytes is the largest cover image accepted.
const maxCoverBytes = 10 << 20

func stagingFolder(id int64) string { return uploadsFolder + "/" + strconv.FormatInt(id, 10) }

// Create starts a draft that files can then be uploaded to.
func (s *Service) Create(ctx context.Context, u *auth.User, d Details) (*Resource, error) {
	if !u.IsAdmin() && !u.CanUpload {
		return nil, ErrCannotUpload
	}
	if err := d.clean(); err != nil {
		return nil, err
	}
	if _, err := s.root(ctx); err != nil {
		return nil, err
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
		(title, category, description, status, folder, created_by, note, created_at, updated_at, published_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.Title, d.Category, d.Description, status, placeholder, userID, d.Note, now, now, published)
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
	r, err := s.editable(ctx, u, id)
	if err != nil {
		return nil, err
	}
	if err := d.clean(); err != nil {
		return nil, err
	}
	if r.Status == Published && (d.Title != r.Title || d.Category != r.Category) {
		s.moveMu.Lock()
		defer s.moveMu.Unlock()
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
		updated_at = ? WHERE id = ?`, d.Title, d.Category, d.Description, d.Note, s.now().Unix(), id); err != nil {
		return nil, err
	}
	return s.byID(ctx, id)
}

// Delete takes a resource away. Its folder goes to the trash under the
// library root for 30 days, and its share links stop working.
func (s *Service) Delete(ctx context.Context, u *auth.User, id int64) error {
	r, err := s.editable(ctx, u, id)
	if err != nil {
		return err
	}
	return s.remove(ctx, r, true)
}

func (s *Service) remove(ctx context.Context, r *Resource, toTrash bool) error {
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	root, err := s.root(ctx)
	if err != nil {
		return err
	}
	dir := abs(root, r.folder)
	if toTrash {
		trash := abs(root, trashFolder+"/"+strconv.FormatInt(s.now().Unix(), 10)+"-"+strconv.FormatInt(r.ID, 10))
		if err := os.MkdirAll(filepath.Dir(trash), 0o755); err != nil {
			return err
		}
		if err := os.Rename(dir, trash); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	} else if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := s.shares.DeleteFor(ctx, share.Target{Kind: share.KindResource, ID: r.ID}); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM resources WHERE id = ?`, r.ID); err != nil {
		return err
	}
	if err := os.Remove(s.coverPath(r.ID)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// filesEditable: the uploader adds files to a draft; the admin also to a
// published resource.
func filesEditable(u *auth.User, r *Resource) error {
	if r.Status == Draft || (u.IsAdmin() && r.Status == Published) {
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
		p = strings.TrimSpace(p)
		if p == "" || strings.HasPrefix(p, ".") {
			return "", ErrInvalidFileName
		}
		parts[i] = place.SafeName(p)
	}
	return strings.Join(parts, "/"), nil
}

// Upload stores one file of size bytes read from body at name inside the
// resource, replacing a file of the same name.
func (s *Service) Upload(ctx context.Context, u *auth.User, id int64, name string, size int64, body io.Reader) (*File, error) {
	r, err := s.editable(ctx, u, id)
	if err != nil {
		return nil, err
	}
	if err := filesEditable(u, r); err != nil {
		return nil, err
	}
	if name, err = cleanName(name); err != nil {
		return nil, err
	}
	// Windows names ignore case: reuse the name of a file that differs only
	// in case, so it is replaced rather than listed twice.
	var existing int64
	err = s.db.QueryRowContext(ctx, `SELECT name, size_bytes FROM resource_files
		WHERE resource_id = ? AND lower(name) = lower(?)`, id, name).Scan(&name, &existing)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if !u.IsAdmin() && u.UploadQuotaBytes > 0 {
		used, err := s.usedBytes(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		if used-existing+size > u.UploadQuotaBytes {
			return nil, ErrQuotaExceeded
		}
	}
	root, err := s.root(ctx)
	if err != nil {
		return nil, err
	}
	if free, err := disk.Free(root); err == nil && uint64(size)+spaceReserve > free {
		return nil, place.ErrNotEnoughSpace
	}

	dir := abs(root, r.folder)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	n, err := io.Copy(tmp, io.LimitReader(body, size+1))
	if err == nil && n != size {
		err = ErrIncomplete
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, ErrIncomplete
		}
		return nil, err
	}

	// The resource may have been submitted or moved while the file came in.
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	now, err := s.byID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := filesEditable(u, now); err != nil {
		return nil, err
	}
	if now.folder != r.folder {
		return nil, ErrIncomplete
	}
	dst := abs(root, r.folder+"/"+name)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return nil, err
	}
	return s.recordFile(ctx, id, name, size, "upload", "")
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

// RemoveFile deletes one file of a resource.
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
	p, _, err := s.FilePath(ctx, r, fileID)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM resource_files WHERE id = ? AND resource_id = ?`, fileID, id)
	return err
}

func (s *Service) coverPath(id int64) string {
	return filepath.Join(s.coverDir, strconv.FormatInt(id, 10))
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
	data, err := io.ReadAll(io.LimitReader(body, maxCoverBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxCoverBytes || !coverTypes[http.DetectContentType(data)] {
		return ErrBadCover
	}
	if err := os.MkdirAll(s.coverDir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.coverDir, ".cover-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, bytes.NewReader(data)); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), s.coverPath(id)); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE resources SET has_cover = 1, updated_at = ? WHERE id = ?`, s.now().Unix(), id)
	return err
}

// Submit finishes a draft. The admin's own resources are published at once;
// a friend's wait for review.
func (s *Service) Submit(ctx context.Context, u *auth.User, id int64) (*Resource, error) {
	r, err := s.editable(ctx, u, id)
	if err != nil {
		return nil, err
	}
	if r.Status != Draft {
		return nil, ErrNotDraft
	}
	if r.FileCount == 0 {
		return nil, ErrNoFiles
	}
	if u.IsAdmin() {
		err = s.publish(ctx, r, nil)
	} else {
		_, err = s.db.ExecContext(ctx, `UPDATE resources SET status = 'pending', updated_at = ? WHERE id = ?`,
			s.now().Unix(), id)
	}
	if err != nil {
		return nil, err
	}
	return s.byID(ctx, id)
}

// publishedFolder is files/<分類>/<名稱>, numbered when the name is taken.
func (s *Service) publishedFolder(ctx context.Context, root string, c Category, title string, id int64) (string, error) {
	base := path.Join("files", c.Label(), place.SafeName(title))
	for i := 1; ; i++ {
		folder := base
		if i > 1 {
			folder = base + " (" + strconv.Itoa(i) + ")"
		}
		var other int64
		err := s.db.QueryRowContext(ctx, `SELECT id FROM resources WHERE lower(folder) = lower(?)`, folder).Scan(&other)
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
			return err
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

// publish moves a resource into files and shows it on the card wall.
// reviewer is set when the admin approved someone else's upload.
func (s *Service) publish(ctx context.Context, r *Resource, reviewer *auth.User) error {
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	root, err := s.root(ctx)
	if err != nil {
		return err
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
