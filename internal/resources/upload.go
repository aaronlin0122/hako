package resources

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/disk"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/place"
)

// Files come in through the browser in pieces, so a big file survives a
// dropped connection or a closed tab: the browser asks where the upload
// stopped and goes on from there. Starting an upload of the same name and
// size in the same resource picks up the one already under way.
const (
	// MaxChunk is the largest piece one request may carry.
	MaxChunk = 64 << 20
	// uploadTTL is how long an upload nobody sends to is kept.
	uploadTTL = 24 * time.Hour
	// abandonedUpload is how long another person's upload of a name holds it
	// with nothing sent before a new start of that name takes it over.
	abandonedUpload = 15 * time.Minute
)

// Errors of piecewise uploads.
var (
	ErrUploadNotFound = apperr.New(apperr.NotFound, "upload_not_found")
	ErrUploadBusy     = apperr.New(apperr.Conflict, "upload_busy")
	// ErrTooManyFiles: a friend's resource holds maxFiles already.
	ErrTooManyFiles = apperr.New(apperr.TooLarge, "resource_too_many_files").With("max", maxFiles)
	// ErrUploadTaken: someone else is sending a file of that name.
	ErrUploadTaken = apperr.New(apperr.Conflict, "upload_taken")
	// ErrNameClash: a folder and a file cannot share a name.
	ErrNameClash = apperr.New(apperr.Conflict, "file_name_clash")
	// ErrFilesFailed ends an import job in which some files were not placed.
	ErrFilesFailed = apperr.New(apperr.Internal, "files_not_imported")
	ErrChunkTooBig = apperr.New(apperr.TooLarge, "chunk_too_big").With("mb", MaxChunk>>20)
)

// OffsetError says a piece did not start where the upload stopped.
type OffsetError struct{ Received int64 }

var errOffset = apperr.New(apperr.Conflict, "upload_offset")

func (e *OffsetError) Error() string { return e.AppError().Error() }

// AppError gives the code to send, with the bytes the server has.
func (e *OffsetError) AppError() *apperr.Error { return errOffset.With("received", e.Received) }

// Upload is a file on its way in.
type Upload struct {
	ID       int64
	Name     string
	Size     int64
	Received int64
	// Sample is a fingerprint of the file's first and last bytes, made by
	// the browser; empty when unknown.
	Sample string
	// File is set once the last piece is in and the file is part of the
	// resource.
	File *File
	// Expires is when an unfinished upload is thrown away; only set by
	// Unfinished.
	Expires time.Time
}

func partialPath(root string, id int64) string {
	return abs(root, partialFolder+"/"+strconv.FormatInt(id, 10))
}

// explorerReads are the kinds of file Explorer opens by itself to show a
// folder holding one: their icon can name a computer elsewhere, which
// Windows then signs in to as whoever browses the folder. An uploaded one is
// kept as text.
var explorerReads = map[string]bool{".lnk": true, ".url": true, ".scf": true, ".library-ms": true, ".searchconnector-ms": true}

// StartUpload begins sending a file of size bytes, whose first and last
// bytes make sample (empty when unknown), to name inside the resource, or
// returns the upload of that same file already under way. An empty file is
// added at once.
func (s *Service) StartUpload(ctx context.Context, u *auth.User, id int64, name string, size int64, sample string) (*Upload, error) {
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
	if explorerReads[strings.ToLower(path.Ext(name))] {
		if name, err = cleanName(name + ".txt"); err != nil {
			return nil, err
		}
	}
	if size < 0 {
		return nil, ErrIncomplete
	}
	// Windows names ignore case: reuse the folders, and the name, of a file
	// that differs only in case, so it is replaced, or put beside the
	// others, rather than listed twice.
	if name, err = s.sameFolders(ctx, id, name); err != nil {
		return nil, err
	}
	var existing int64
	err = s.db.QueryRowContext(ctx, `SELECT name, size_bytes FROM resource_files
		WHERE resource_id = ? AND fold(name) = fold(?)`, id, name).Scan(&name, &existing)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	// A file where a folder of that name is, or the other way round, could
	// not be put in place once it had all come: whichever came second
	// would never finish, the first already there or still coming.
	var clash bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM (
		SELECT name FROM resource_files WHERE resource_id = ? UNION ALL SELECT name FROM uploads WHERE resource_id = ?)
		WHERE fold(substr(name, 1, length(?) + 1)) = fold(?) || '/' OR fold(substr(?, 1, length(name) + 1)) = fold(name) || '/')`,
		id, id, name, name, name).Scan(&clash); err != nil {
		return nil, err
	}
	if clash {
		return nil, ErrNameClash
	}

	root, err := s.root(ctx)
	if err != nil {
		return nil, err
	}
	fresh := func() *Upload { return &Upload{Name: name, Size: size, Sample: sample} }
	up := fresh()
	var ownerID, touched int64
	// Who has the name; the rest is read once the upload is claimed.
	err = s.db.QueryRowContext(ctx, `SELECT id, user_id FROM uploads
		WHERE resource_id = ? AND fold(name) = fold(?)`, id, name).Scan(&up.ID, &ownerID)
	switch {
	case err == nil && ownerID != u.ID:
		// Another person's upload of that name: it keeps the name while it
		// goes on, and gives it up once left alone a while.
		if !s.claimUpload(up.ID) {
			return nil, ErrUploadTaken
		}
		if err := s.reread(ctx, up, &touched); err != nil || s.now().Sub(time.Unix(touched, 0)) < abandonedUpload {
			s.releaseUpload(up.ID)
			return nil, cmp.Or[error](err, ErrUploadTaken)
		}
		err := s.dropUpload(ctx, root, up.ID)
		s.releaseUpload(up.ID)
		if err != nil {
			return nil, err
		}
		up = fresh()
	case err == nil:
		if !s.claimUpload(up.ID) {
			return nil, ErrUploadBusy
		}
		defer s.releaseUpload(up.ID)
		err := s.reread(ctx, up, &touched)
		if errors.Is(err, ErrUploadBusy) {
			// It finished meanwhile: this is a new start of the name.
			up = fresh()
			break
		}
		if err != nil {
			return nil, err
		}
		if _, err := os.Stat(partialPath(root, up.ID)); err == nil && up.Size == size && up.Sample == sample {
			// All of it came, but putting it in place failed: try again.
			if up.Received == up.Size {
				return s.finishUpload(ctx, u, root, up)
			}
			return up, nil
		}
		// Another file, or the bytes are gone: start over.
		if err := s.dropUpload(ctx, root, up.ID); err != nil {
			return nil, err
		}
		up = fresh()
	case !errors.Is(err, sql.ErrNoRows):
		return nil, err
	}

	if up.ID, err = s.startUpload(ctx, u, root, id, up, existing); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs(root, partialFolder), 0o755); err != nil {
		return nil, err
	}
	f, err := os.Create(partialPath(root, up.ID))
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	if size == 0 {
		return s.finishUpload(ctx, u, root, up)
	}
	return up, nil
}

// sameFolders spells name's folders as a file or upload in the resource
// already does, the deepest that matches deciding.
func (s *Service) sameFolders(ctx context.Context, id int64, name string) (string, error) {
	for i := strings.LastIndex(name, "/"); i > 0; i = strings.LastIndex(name[:i], "/") {
		folder := name[:i]
		var spelled string
		err := s.db.QueryRowContext(ctx, `SELECT substr(name, 1, length(?)) FROM (
			SELECT name FROM resource_files WHERE resource_id = ? UNION ALL SELECT name FROM uploads WHERE resource_id = ?)
			WHERE fold(substr(name, 1, length(?) + 1)) = fold(?) || '/' LIMIT 1`, folder, id, id, folder, folder).Scan(&spelled)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return "", err
		}
		return spelled + name[i:], nil
	}
	return name, nil
}

// reread reads up again once claimed: a piece may have come in since it
// was first read. ErrUploadBusy when it finished or went meanwhile.
func (s *Service) reread(ctx context.Context, up *Upload, touched *int64) error {
	err := s.db.QueryRowContext(ctx, `SELECT size_bytes, received_bytes, sample, updated_at FROM uploads WHERE id = ?`, up.ID).
		Scan(&up.Size, &up.Received, &up.Sample, touched)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUploadBusy
	}
	return err
}

// startUpload adds the upload's row once checkRoom lets it, unless another
// start of the name came first.
func (s *Service) startUpload(ctx context.Context, u *auth.User, root string, id int64, up *Upload, existing int64) (int64, error) {
	s.roomMu.Lock()
	defer s.roomMu.Unlock()
	name := up.Name
	if err := s.checkRoom(ctx, u, root, id, name, up.Size, existing); err != nil {
		return 0, err
	}
	// Empty files cost no quota, but each is a row, a file and folders,
	// and each start reads through the names of all.
	if !u.IsAdmin() {
		var files int
		if err := s.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM resource_files WHERE resource_id = ?)
			+ (SELECT COUNT(*) FROM uploads WHERE resource_id = ?)`, id, id).Scan(&files); err != nil {
			return 0, err
		}
		if files >= maxFiles {
			return 0, ErrTooManyFiles
		}
	}
	// Under this lock fold() sees every other start of the name, in any
	// script's case (the unique index folds ASCII only).
	var started bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM uploads WHERE resource_id = ? AND fold(name) = fold(?))`,
		id, name).Scan(&started); err != nil || started {
		return 0, cmp.Or[error](err, ErrUploadBusy)
	}
	now := s.now().Unix()
	res, err := s.db.ExecContext(ctx, `INSERT INTO uploads (resource_id, user_id, name, size_bytes, sample, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, id, u.ID, name, up.Size, up.Sample, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// checkRoom refuses an upload of size bytes, in place of a file of
// existing bytes, that would go over the user's quota, counting uploads
// still under way, or fill the disk with what they all have still to send.
func (s *Service) checkRoom(ctx context.Context, u *auth.User, root string, id int64, name string, size, existing int64) error {
	grow := size - existing
	// The upload of the name being started again counts as grow alone:
	// UsedBytes holds it as its size less the file it replaces.
	var own, coming int64
	if err := s.db.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(CASE WHEN user_id = ? AND resource_id = ? AND fold(name) = fold(?) THEN size_bytes END), 0),
		COALESCE(SUM(CASE WHEN NOT (resource_id = ? AND fold(name) = fold(?)) THEN size_bytes - received_bytes END), 0)
		FROM uploads`, u.ID, id, name, id, name).Scan(&own, &coming); err != nil {
		return err
	}
	if !u.IsAdmin() && u.UploadQuotaBytes > 0 {
		used, err := s.UsedBytes(ctx, u.ID)
		if err != nil {
			return err
		}
		if used-max(0, own-existing)+grow > u.UploadQuotaBytes {
			return ErrQuotaExceeded
		}
	}
	if free, err := disk.Free(root); err == nil && grow > 0 && uint64(grow+coming)+spaceReserve > free {
		return place.ErrNotEnoughSpace
	}
	return nil
}

// Unfinished lists u's uploads to resource id that stopped part way: no
// page is sending them now. Each is kept for uploadTTL after its last piece,
// counting against u's quota, unless it is picked up or cancelled.
func (s *Service) Unfinished(ctx context.Context, u *auth.User, id int64) ([]Upload, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, size_bytes, received_bytes, updated_at FROM uploads
		WHERE resource_id = ? AND user_id = ? ORDER BY name`, id, u.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Upload
	for rows.Next() {
		var up Upload
		var at int64
		if err := rows.Scan(&up.ID, &up.Name, &up.Size, &up.Received, &at); err != nil {
			return nil, err
		}
		if s.isWriting(up.ID) {
			continue
		}
		up.Expires = time.Unix(at, 0).Add(uploadTTL)
		out = append(out, up)
	}
	return out, rows.Err()
}

// UploadStatus says how far an upload got, for a browser that lost track.
func (s *Service) UploadStatus(ctx context.Context, u *auth.User, id, uploadID int64) (*Upload, error) {
	up, _, err := s.ownUpload(ctx, u, id, uploadID)
	return up, err
}

func (s *Service) ownUpload(ctx context.Context, u *auth.User, id, uploadID int64) (*Upload, *Resource, error) {
	r, err := s.editable(ctx, u, id)
	if err != nil {
		return nil, nil, err
	}
	up := &Upload{ID: uploadID}
	err = s.db.QueryRowContext(ctx, `SELECT name, size_bytes, received_bytes FROM uploads
		WHERE id = ? AND resource_id = ? AND user_id = ?`, uploadID, id, u.ID).Scan(&up.Name, &up.Size, &up.Received)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrUploadNotFound
	}
	return up, r, err
}

// WriteChunk adds the next length bytes of an upload, which must start where
// the upload stopped. The last piece makes the file part of the resource.
func (s *Service) WriteChunk(ctx context.Context, u *auth.User, id, uploadID, offset, length int64, body io.Reader) (*Upload, error) {
	if length > MaxChunk {
		return nil, ErrChunkTooBig
	}
	// Only its owner may hold it busy.
	if _, _, err := s.ownUpload(ctx, u, id, uploadID); err != nil {
		return nil, err
	}
	if !s.claimUpload(uploadID) {
		return nil, ErrUploadBusy
	}
	defer s.releaseUpload(uploadID)
	up, r, err := s.ownUpload(ctx, u, id, uploadID)
	if err != nil {
		return nil, err
	}
	if err := filesEditable(u, r); err != nil {
		return nil, s.letGo(ctx, uploadID, err)
	}
	if offset != up.Received {
		return nil, &OffsetError{Received: up.Received}
	}
	root, err := s.root(ctx)
	if err != nil {
		return nil, err
	}
	// Everything came before, but putting it in place failed: try again.
	if length == 0 && up.Received == up.Size {
		return s.finishUpload(ctx, u, root, up)
	}
	if length <= 0 || offset+length > up.Size {
		return nil, ErrIncomplete
	}

	f, err := os.OpenFile(partialPath(root, uploadID), os.O_WRONLY, 0)
	if errors.Is(err, fs.ErrNotExist) {
		if err := s.dropUpload(ctx, root, uploadID); err != nil {
			return nil, err
		}
		return nil, ErrUploadNotFound
	}
	if err != nil {
		return nil, err
	}
	_, err = f.Seek(offset, io.SeekStart)
	var n int64
	if err == nil {
		n, err = io.Copy(f, io.LimitReader(body, length+1))
	}
	if err == nil && n != length {
		err = ErrIncomplete
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, ErrIncomplete
		}
		return nil, err
	}

	up.Received += length
	now := s.now().Unix()
	if _, err := s.db.ExecContext(ctx, `UPDATE uploads SET received_bytes = ?, updated_at = ? WHERE id = ?`,
		up.Received, now, uploadID); err != nil {
		return nil, err
	}
	// Sending counts as adding to the draft, so it is not cleaned up.
	if _, err := s.db.ExecContext(ctx, `UPDATE resources SET updated_at = ? WHERE id = ?`, now, id); err != nil {
		return nil, err
	}
	if up.Received < up.Size {
		return up, nil
	}
	return s.finishUpload(ctx, u, root, up)
}

// finishUpload moves a complete upload into the resource's folder.
func (s *Service) finishUpload(ctx context.Context, u *auth.User, root string, up *Upload) (*Upload, error) {
	// A file moved into place is recorded even if the request goes meanwhile.
	ctx = context.WithoutCancel(ctx)
	var id int64
	if err := s.db.QueryRowContext(ctx, `SELECT resource_id FROM uploads WHERE id = ?`, up.ID).Scan(&id); err != nil {
		return nil, err
	}
	src := partialPath(root, up.ID)
	// Gone: moved into place before a crash cut the recording short.
	placed := false
	if err := os.Truncate(src, up.Size); errors.Is(err, fs.ErrNotExist) {
		placed = true
	} else if err != nil {
		return nil, err
	}

	// The resource may have been submitted or moved while the file came in.
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	r, err := s.byID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := filesEditable(u, r); err != nil {
		return nil, s.letGo(ctx, up.ID, err)
	}
	dst := abs(root, r.folder+"/"+up.Name)
	if placed {
		// What is there is recorded only if it is the whole file; else
		// the upload goes, for the client to send it again from the start.
		if fi, err := os.Stat(dst); err != nil || !fi.Mode().IsRegular() || fi.Size() != up.Size {
			return nil, s.letGo(ctx, up.ID, ErrUploadNotFound)
		}
	} else {
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		// In a published resource a file of that name goes to the trash,
		// as RemoveFile would put it, rather than be overwritten: sent
		// again by mistake, what people were downloading is still there
		// for 30 days. A draft's uploader only replaces their own file,
		// which would else count against their quota twice.
		var old string
		var oldUploaded int64
		if r.Status == Published {
			if old, oldUploaded, err = s.setAside(ctx, root, r.ID, up.ID, dst, up.Name); err != nil {
				return nil, err
			}
		}
		// On Windows a file being downloaded or watched cannot be replaced.
		if err := os.Rename(src, dst); err != nil {
			if old != "" {
				_ = os.Rename(old, dst)
			}
			return nil, place.InUse(err)
		}
		if old != "" {
			if err := s.keepInQuota(ctx, r.CreatedBy, oldUploaded); err != nil {
				return nil, err
			}
		}
	}
	// A file sent in over the web is from the internet to whoever opens
	// it here.
	place.MarkFromInternet(dst)
	// The file is recorded before the upload goes, so its bytes count
	// against the quota all the while.
	if up.File, err = s.recordFile(ctx, id, up.Name, up.Size, "upload", ""); err != nil {
		return nil, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM uploads WHERE id = ?`, up.ID); err != nil {
		return nil, err
	}
	return up, nil
}

// setAside moves the file at dst, recorded in resource id as name, into
// the trash, a place of its own for the upload replacing it, and says where it went and how many of its bytes were
// uploaded, to count against the uploader's quota once the new file is in.
// Nothing there, it moves nothing.
func (s *Service) setAside(ctx context.Context, root string, id, uploadID int64, dst, name string) (string, int64, error) {
	fi, err := os.Stat(dst)
	if errors.Is(err, fs.ErrNotExist) {
		return "", 0, nil
	}
	if err != nil {
		return "", 0, err
	}
	if !fi.Mode().IsRegular() {
		return "", 0, ErrNameClash
	}
	uploaded, err := s.uploadedBytes(ctx, `resource_id = ? AND name = ?`, id, name)
	if err != nil {
		return "", 0, err
	}
	trash := abs(root, fmt.Sprintf("%s/%d-%d-replaced-%d/%s", library.TrashDir, s.now().Unix(), id, uploadID, path.Base(name)))
	if err := os.MkdirAll(filepath.Dir(trash), 0o755); err != nil {
		return "", 0, err
	}
	if err := os.Rename(dst, trash); err != nil {
		return "", 0, place.InUse(err)
	}
	return trash, uploaded, nil
}

// letGo throws away an upload that can never be put in, as the resource
// takes no more files, rather than keep it against the quota for a day,
// and returns why.
func (s *Service) letGo(ctx context.Context, uploadID int64, why error) error {
	root, err := s.root(ctx)
	if err == nil {
		err = s.dropUpload(ctx, root, uploadID)
	}
	return errors.Join(why, err)
}

// CancelUpload stops an upload and deletes what came in.
func (s *Service) CancelUpload(ctx context.Context, u *auth.User, id, uploadID int64) error {
	if _, _, err := s.ownUpload(ctx, u, id, uploadID); err != nil {
		return err
	}
	if !s.claimUpload(uploadID) {
		return ErrUploadBusy
	}
	defer s.releaseUpload(uploadID)
	root, err := s.root(ctx)
	if err != nil {
		return err
	}
	return s.dropUpload(ctx, root, uploadID)
}

func (s *Service) dropUpload(ctx context.Context, root string, uploadID int64) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM uploads WHERE id = ?`, uploadID); err != nil {
		return err
	}
	if err := os.Remove(partialPath(root, uploadID)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// dropUploads drops the uploads into a resource that no request is writing
// to; one that is fails once it is in, as the resource takes no more files.
func (s *Service) dropUploads(ctx context.Context, id int64) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM uploads WHERE resource_id = ?`, id)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var up int64
		if err := rows.Scan(&up); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, up)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return err
	}
	root, err := s.root(ctx)
	if err != nil {
		return err
	}
	for _, up := range ids {
		if !s.claimUpload(up) {
			continue
		}
		err := s.dropUpload(ctx, root, up)
		s.releaseUpload(up)
		if err != nil {
			return err
		}
	}
	return nil
}

// claimUpload lets one request at a time write to an upload.
func (s *Service) claimUpload(id int64) bool {
	s.uploadMu.Lock()
	defer s.uploadMu.Unlock()
	if s.writing[id] {
		return false
	}
	if s.writing == nil {
		s.writing = map[int64]bool{}
	}
	s.writing[id] = true
	return true
}

func (s *Service) releaseUpload(id int64) {
	s.uploadMu.Lock()
	defer s.uploadMu.Unlock()
	delete(s.writing, id)
}

// cleanUploads deletes uploads nobody sent to for a day, and partial files
// left without an upload, such as those of a deleted resource.
func (s *Service) cleanUploads(ctx context.Context, root string) error {
	before := s.now().Add(-uploadTTL).Unix()
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM uploads WHERE updated_at < ?`, before)
	if err != nil {
		return err
	}
	var stale []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		stale = append(stale, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var errs []error
	for _, id := range stale {
		// One written to this very moment, or since the list, is not stale
		// after all.
		if !s.claimUpload(id) {
			continue
		}
		res, err := s.db.ExecContext(ctx, `DELETE FROM uploads WHERE id = ? AND updated_at < ?`, id, before)
		if err == nil {
			if n, _ := res.RowsAffected(); n > 0 {
				err = os.Remove(partialPath(root, id))
				if errors.Is(err, fs.ErrNotExist) {
					err = nil
				}
			}
		}
		if err != nil {
			errs = append(errs, err)
		}
		s.releaseUpload(id)
	}

	entries, err := os.ReadDir(abs(root, partialFolder))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		errs = append(errs, err)
	}
	for _, e := range entries {
		id, err := strconv.ParseInt(e.Name(), 10, 64)
		var n int
		if err == nil {
			if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM uploads WHERE id = ?`, id).Scan(&n); err != nil {
				return err
			}
		}
		if n == 0 && !s.isWriting(id) {
			if err := os.Remove(abs(root, partialFolder+"/"+e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

func (s *Service) isWriting(id int64) bool {
	s.uploadMu.Lock()
	defer s.uploadMu.Unlock()
	return s.writing[id]
}
