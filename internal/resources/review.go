package resources

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/share"
)

// undoWindow is how long after a decision the admin can take it back.
const undoWindow = 7 * 24 * time.Hour

// Reviews is the admin's review page.
type Reviews struct {
	// Pending uploads, oldest first, each with its files.
	Pending []Resource
	// Recent decisions, newest first.
	Recent []Resource
	// StagingBytes is what unpublished uploads take on the library's volume.
	StagingBytes int64
	FreeBytes    uint64
}

// Reviews returns what waits for the admin and what was decided lately.
func (s *Service) Reviews(ctx context.Context) (*Reviews, error) {
	// By when the upload began: an undone decision changes updated_at, and
	// would move it in the queue.
	pending, err := s.query(ctx, `WHERE r.status = 'pending' ORDER BY r.created_at, r.id`)
	if err != nil {
		return nil, err
	}
	for i := range pending {
		if pending[i].Files, err = s.files(ctx, pending[i].ID); err != nil {
			return nil, err
		}
	}
	// Only decisions that can still be undone.
	recent, err := s.query(ctx, `WHERE r.reviewed_at > ? AND r.status IN ('published', 'rejected')
		ORDER BY r.reviewed_at DESC, r.id DESC LIMIT 20`, s.now().Add(-undoWindow).Unix())
	if err != nil {
		return nil, err
	}
	out := &Reviews{Pending: pending, Recent: recent}
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(f.size_bytes), 0) FROM resource_files f
		JOIN resources r ON r.id = f.resource_id WHERE r.status != 'published'`).Scan(&out.StagingBytes); err != nil {
		return nil, err
	}
	st, err := s.lib.Status(ctx)
	if err != nil {
		return nil, err
	}
	out.FreeBytes = st.FreeBytes
	return out, nil
}

func (s *Service) pending(ctx context.Context, id int64) (*Resource, error) {
	r, err := s.byID(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.Status != Pending {
		return nil, ErrNotPending
	}
	return r, nil
}

// Approve publishes a friend's upload.
func (s *Service) Approve(ctx context.Context, admin *auth.User, id int64) error {
	r, err := s.pending(ctx, id)
	if err != nil {
		return err
	}
	if r.Manga {
		return ErrMangaUpload
	}
	return s.publish(ctx, r, admin)
}

// MangaUploads returns the folders of the manga uploads waiting for the
// admin, by id: the import of manga reads them from there.
func (s *Service) MangaUploads(ctx context.Context) (map[int64]string, error) {
	root, err := s.root(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, folder FROM resources WHERE manga = 1 AND status = 'pending'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var (
			id     int64
			folder string
		)
		if err := rows.Scan(&id, &folder); err != nil {
			return nil, err
		}
		out[id] = abs(root, folder)
	}
	return out, rows.Err()
}

// FinishMangaUpload takes away a manga upload whose volumes the admin
// imported. What the import left in its folder goes to the trash.
func (s *Service) FinishMangaUpload(ctx context.Context, id int64) error {
	r, err := s.pending(ctx, id)
	if err != nil {
		return err
	}
	if !r.Manga {
		return ErrNotFound
	}
	return s.remove(ctx, r.ID, true, func(r *Resource) error {
		if r.Status != Pending {
			return ErrNotPending
		}
		return nil
	})
}

// SettleMangaUpload takes away a friend's manga upload that the admin made
// a series where it is: its files are the series' now, and stay.
func (s *Service) SettleMangaUpload(ctx context.Context, id int64) error {
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	r, err := s.pending(ctx, id)
	if err != nil {
		return err
	}
	if !r.Manga {
		return ErrNotFound
	}
	return s.dropRow(ctx, r.ID)
}

// InFriendFolder is the folder of a friend's upload that is in their own
// folder, relative to the root; "" for one in the staging folder.
func (r *Resource) InFriendFolder() string {
	if within(library.FriendsDir, r.folder) {
		return r.folder
	}
	return ""
}

// Reject turns a friend's upload down with a reason they will see. Its
// files are deleted after a week unless the decision is undone.
func (s *Service) Reject(ctx context.Context, admin *auth.User, id int64, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > 200 {
		return ErrReasonTooLong
	}
	// Under moveMu: an approval moving the folder at the same time finishes
	// first, and this one then finds it no longer pending.
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	now := s.now().Unix()
	res, err := s.db.ExecContext(ctx, `UPDATE resources SET status = 'rejected', reject_reason = ?, reviewed_by = ?,
		reviewed_at = ?, updated_at = ? WHERE id = ? AND status = 'pending'`, reason, admin.ID, now, now, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		if _, perr := s.pending(ctx, id); perr != nil {
			return perr
		}
		if err != nil {
			return err
		}
		return ErrNotPending
	}
	return nil
}

// Undo puts a recently approved or rejected upload back in review. An
// approved one leaves the card wall, and its share links stop working.
func (s *Service) Undo(ctx context.Context, id int64) error {
	// Read and moved under moveMu, like an edit.
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	r, err := s.byID(ctx, id)
	if err != nil {
		return err
	}
	if r.ReviewedAt == nil || s.now().Sub(*r.ReviewedAt) > undoWindow || (r.Status != Published && r.Status != Rejected) {
		return ErrCannotUndo
	}
	back := map[string]any{"status": Pending, "reject_reason": "", "reviewed_by": nil, "reviewed_at": nil,
		"published_at": nil}
	root, err := s.root(ctx)
	if err != nil {
		return err
	}
	// A friend's upload stays in their folder; one published from the
	// staging folder goes back there.
	folder := r.folder
	if r.Status == Published && r.InFriendFolder() == "" {
		folder = stagingFolder(r.ID)
	}
	if r.Status == Rejected {
		return s.moveFolder(ctx, root, r, folder, back)
	}
	// Links go only once it has: a move that fails (a file in use) leaves it
	// published, links and all.
	if err := s.moveFolder(ctx, root, r, folder, back); err != nil {
		return err
	}
	return s.shares.DeleteFor(ctx, share.Target{Kind: share.KindResource, ID: r.ID})
}

// CountPending returns how many uploads wait for the admin's review.
func (s *Service) CountPending(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM resources WHERE status = 'pending'`).Scan(&n)
	return n, err
}
