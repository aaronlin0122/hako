package auth

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/aaronlin0122/hako/internal/apperr"
)

// Errors of roles.
var (
	ErrRoleNotFound = apperr.New(apperr.NotFound, "role_not_found")
	ErrRoleName     = apperr.New(apperr.Invalid, "invalid_role_name")
	ErrRoleTaken    = apperr.New(apperr.Conflict, "role_name_taken")
	// ErrBaseRole: the base role is every friend's and cannot go.
	ErrBaseRole = apperr.New(apperr.Conflict, "base_role")
)

// all is what the admin may do.
var all = Permissions{Anime: AccessDownload, Resources: AccessDownload, Manga: AccessDownload, Music: AccessDownload, R18: true,
	CanUpload: true, CanOrganize: true, CanTrash: true, SkipReview: true, CanShare: true}

// Role is a set of permissions given to friends, as on Discord: a role only
// grants. The base role, with no name, is every friend's.
type Role struct {
	ID   int64
	Name string
	Base bool
	Permissions
	// Members is how many friends have it; for the base role, every friend.
	Members int
}

const roleSelect = `SELECT r.id, r.name, r.base, r.anime_access, r.resources_access, r.manga_access, r.music_access, r.can_r18,
	r.can_upload, r.upload_quota_bytes, r.can_organize, r.can_trash, r.skip_review, r.can_share,
	CASE WHEN r.base THEN (SELECT COUNT(*) FROM users WHERE role = 'friend')
		ELSE (SELECT COUNT(*) FROM user_roles WHERE role_id = r.id) END
	FROM roles r`

func scanRole(r scanner) (*Role, error) {
	var x Role
	err := r.Scan(&x.ID, &x.Name, &x.Base, &x.Anime, &x.Resources, &x.Manga, &x.Music, &x.R18, &x.CanUpload,
		&x.UploadQuotaBytes, &x.CanOrganize, &x.CanTrash, &x.SkipReview, &x.CanShare, &x.Members)
	return &x, err
}

// Roles lists every role, the base role first, then by name.
func (s *Service) Roles(ctx context.Context) ([]Role, error) {
	rows, err := s.db.QueryContext(ctx, roleSelect+` ORDER BY r.base DESC, r.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Role
	for rows.Next() {
		r, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

func (s *Service) role(ctx context.Context, id int64) (*Role, error) {
	r, err := scanRole(s.db.QueryRowContext(ctx, roleSelect+` WHERE r.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrRoleNotFound
	}
	return r, err
}

func roleName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 30 {
		return "", ErrRoleName
	}
	return name, nil
}

// CreateRole adds a role named name that grants p.
func (s *Service) CreateRole(ctx context.Context, name string, p Permissions) (*Role, error) {
	name, err := roleName(name)
	if err != nil {
		return nil, err
	}
	p = p.clean()
	var id int64
	err = s.db.QueryRowContext(ctx, `INSERT INTO roles (name, anime_access, resources_access, manga_access, music_access,
		can_r18, can_upload, upload_quota_bytes, can_organize, can_trash, skip_review, can_share, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		name, p.Anime, p.Resources, p.Manga, p.Music, p.R18, p.CanUpload, p.UploadQuotaBytes, p.CanOrganize, p.CanTrash,
		p.SkipReview, p.CanShare, s.now().Unix()).Scan(&id)
	if err != nil {
		return nil, nameTaken(err)
	}
	return s.role(ctx, id)
}

// UpdateRole renames a role and changes what it grants. The base role keeps
// having no name.
func (s *Service) UpdateRole(ctx context.Context, id int64, name string, p Permissions) (*Role, error) {
	r, err := s.role(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.Base {
		name = ""
	} else if name, err = roleName(name); err != nil {
		return nil, err
	}
	p = p.clean()
	if _, err := s.db.ExecContext(ctx, `UPDATE roles SET name = ?, anime_access = ?, resources_access = ?,
		manga_access = ?, music_access = ?, can_r18 = ?, can_upload = ?, upload_quota_bytes = ?, can_organize = ?,
		can_trash = ?, skip_review = ?, can_share = ? WHERE id = ?`,
		name, p.Anime, p.Resources, p.Manga, p.Music, p.R18, p.CanUpload, p.UploadQuotaBytes, p.CanOrganize, p.CanTrash,
		p.SkipReview, p.CanShare, id); err != nil {
		return nil, nameTaken(err)
	}
	return s.role(ctx, id)
}

// DeleteRole takes a role away from everyone who has it.
func (s *Service) DeleteRole(ctx context.Context, id int64) error {
	r, err := s.role(ctx, id)
	if err != nil {
		return err
	}
	if r.Base {
		return ErrBaseRole
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM roles WHERE id = ?`, id)
	return err
}

func nameTaken(err error) error {
	if strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return ErrRoleTaken
	}
	return err
}

// giveRoles adds each of roles with insert, which takes owner and a role;
// the base role, every friend's anyway, is left out.
func giveRoles(ctx context.Context, tx *sql.Tx, insert string, owner int64, roles []int64) error {
	for _, id := range roles {
		var base bool
		err := tx.QueryRowContext(ctx, `SELECT base FROM roles WHERE id = ?`, id).Scan(&base)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrRoleNotFound
		}
		if err != nil {
			return err
		}
		if base {
			continue
		}
		if _, err := tx.ExecContext(ctx, insert+` ON CONFLICT DO NOTHING`, owner, id); err != nil {
			return err
		}
	}
	return nil
}

// granted is what roles grant together, the base role's included, as they
// stand now.
func (s *Service) granted(ctx context.Context, roles []int64) (Permissions, error) {
	var p Permissions
	ids := make([]string, len(roles))
	for i, id := range roles {
		ids[i] = strconv.FormatInt(id, 10)
	}
	rows, err := s.db.QueryContext(ctx, roleSelect+` WHERE r.base OR r.id IN (SELECT value FROM json_each(?))`,
		"["+strings.Join(ids, ",")+"]")
	if err != nil {
		return p, err
	}
	defer rows.Close()
	unlimited := false
	for rows.Next() {
		r, err := scanRole(rows)
		if err != nil {
			return p, err
		}
		p.Anime, p.Resources, p.Manga = max(p.Anime, r.Anime), max(p.Resources, r.Resources), max(p.Manga, r.Manga)
		p.Music = max(p.Music, r.Music)
		p.R18, p.CanOrganize, p.CanTrash = p.R18 || r.R18, p.CanOrganize || r.CanOrganize, p.CanTrash || r.CanTrash
		p.SkipReview, p.CanShare = p.SkipReview || r.SkipReview, p.CanShare || r.CanShare
		if r.CanUpload {
			p.CanUpload = true
			unlimited = unlimited || r.UploadQuotaBytes == 0
			p.UploadQuotaBytes = max(p.UploadQuotaBytes, r.UploadQuotaBytes)
		}
	}
	if unlimited {
		p.UploadQuotaBytes = 0
	}
	return p, rows.Err()
}

// idList reads a comma-separated list of ids, as group_concat makes.
func idList(s string) []int64 {
	var out []int64
	for f := range strings.SplitSeq(s, ",") {
		if id, err := strconv.ParseInt(f, 10, 64); err == nil {
			out = append(out, id)
		}
	}
	return out
}
