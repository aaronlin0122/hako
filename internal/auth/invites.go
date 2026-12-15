package auth

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aaronlin0122/hako/internal/secret"
)

// Invite is a one-time link that lets a friend create an account.
type Invite struct {
	ID          int64
	Note        string
	Permissions Permissions
	CreatedBy   string
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

// CreateInvite makes a one-time invite link valid for seven days. It returns
// the token that goes into the link.
func (s *Service) CreateInvite(ctx context.Context, createdBy int64, note string, p Permissions) (string, *Invite, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 40 {
		return "", nil, ErrInvalidNote
	}
	p = p.clean()
	token, hash, err := secret.NewToken()
	if err != nil {
		return "", nil, err
	}
	now := s.now()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO invites (token_hash, note, anime_access, resources_access, manga_access, can_r18, can_upload,
			upload_quota_bytes, created_by, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		hash, note, p.Anime, p.Resources, p.Manga, p.R18, p.CanUpload, p.UploadQuotaBytes, createdBy, now.Unix(), now.Add(inviteTTL).Unix())
	if err != nil {
		return "", nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return "", nil, err
	}
	inv, err := s.inviteWhere(ctx, `i.id = ?`, id)
	return token, inv, err
}

// PendingInvites lists invites that are neither used, revoked nor expired.
func (s *Service) PendingInvites(ctx context.Context) ([]Invite, error) {
	rows, err := s.db.QueryContext(ctx, inviteSelect+
		` WHERE i.used_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > ? ORDER BY i.created_at DESC`,
		s.now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Invite
	for rows.Next() {
		inv, err := scanInvite(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *inv)
	}
	return out, rows.Err()
}

// RevokeInvite makes a pending invite unusable and returns its note; nothing
// happens to one already used or revoked.
func (s *Service) RevokeInvite(ctx context.Context, id int64) (note string, err error) {
	err = s.db.QueryRowContext(ctx,
		`UPDATE invites SET revoked_at = ? WHERE id = ? AND used_at IS NULL AND revoked_at IS NULL RETURNING note`,
		s.now().Unix(), id).Scan(&note)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return note, err
}

// LookupInvite returns a usable invite by its link token, or ErrInviteInvalid.
// The reason an invite is unusable (expired, used, revoked, never existed) is
// deliberately not revealed.
func (s *Service) LookupInvite(ctx context.Context, token string) (*Invite, error) {
	inv, err := s.inviteWhere(ctx,
		`i.token_hash = ? AND i.used_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > ?`,
		secret.HashToken(token), s.now().Unix())
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInviteInvalid
	}
	return inv, err
}

// AcceptInvite creates a friend account from an invite and uses it up.
func (s *Service) AcceptInvite(ctx context.Context, token, username, displayName, password string) (*User, error) {
	username, err := normalizeUsername(username)
	if err != nil {
		return nil, err
	}
	displayName, err = normalizeDisplayName(displayName)
	if err != nil {
		return nil, err
	}
	if err := checkPasswordStrength(password); err != nil {
		return nil, err
	}
	// A link that is no good is refused before the costly hash, and again
	// below, once it is about to be used up.
	var live bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM invites
		WHERE token_hash = ? AND used_at IS NULL AND revoked_at IS NULL AND expires_at > ?)`,
		secret.HashToken(token), s.now().Unix()).Scan(&live); err != nil {
		return nil, err
	}
	if !live {
		return nil, ErrInviteInvalid
	}
	// Nor is a name already taken hashed for: the link, not used up by
	// it, would else keep the hashing busy for as long as it lasts.
	var nameTaken bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE username = ?)`, username).Scan(&nameTaken); err != nil {
		return nil, err
	}
	if nameTaken {
		return nil, ErrUsernameTaken
	}
	hash, err := secret.HashPassword(ctx, password)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	now := s.now()
	var (
		inviteID int64
		p        Permissions
	)
	err = tx.QueryRowContext(ctx,
		`SELECT id, anime_access, resources_access, manga_access, can_r18, can_upload, upload_quota_bytes FROM invites
		 WHERE token_hash = ? AND used_at IS NULL AND revoked_at IS NULL AND expires_at > ?`,
		secret.HashToken(token), now.Unix(),
	).Scan(&inviteID, &p.Anime, &p.Resources, &p.Manga, &p.R18, &p.CanUpload, &p.UploadQuotaBytes)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInviteInvalid
	}
	if err != nil {
		return nil, err
	}
	var taken int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE username = ?`, username).Scan(&taken); err != nil {
		return nil, err
	}
	if taken > 0 {
		return nil, ErrUsernameTaken
	}
	userID, err := insertUser(ctx, tx, username, displayName, hash, RoleFriend, p, now)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE invites SET used_at = ?, used_by = ? WHERE id = ?`, now.Unix(), userID, inviteID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.userByID(ctx, userID)
}

const inviteSelect = `SELECT i.id, i.note, i.anime_access, i.resources_access, i.manga_access, i.can_r18, i.can_upload, i.upload_quota_bytes,
	u.display_name, i.created_at, i.expires_at
	FROM invites i JOIN users u ON u.id = i.created_by`

func scanInvite(r scanner) (*Invite, error) {
	var (
		inv              Invite
		created, expires int64
	)
	if err := r.Scan(&inv.ID, &inv.Note, &inv.Permissions.Anime, &inv.Permissions.Resources, &inv.Permissions.Manga,
		&inv.Permissions.R18,
		&inv.Permissions.CanUpload, &inv.Permissions.UploadQuotaBytes, &inv.CreatedBy, &created, &expires); err != nil {
		return nil, err
	}
	inv.CreatedAt = time.Unix(created, 0)
	inv.ExpiresAt = time.Unix(expires, 0)
	return &inv, nil
}

func (s *Service) inviteWhere(ctx context.Context, where string, args ...any) (*Invite, error) {
	return scanInvite(s.db.QueryRowContext(ctx, inviteSelect+` WHERE `+where, args...))
}
