// Package activity keeps the access log: who did what, when and from where.
// Logins, account changes, watching and downloading are all recorded, so the
// owner can see how the server is used once it is open to the internet.
package activity

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"
)

// Action is what happened.
type Action string

// Actions, grouped as the log page shows them.
const (
	// Logins.
	Login        Action = "login"
	LoginFailed  Action = "login_failed"
	LoginLocked  Action = "login_locked"
	Logout       Action = "logout"
	SessionEnded Action = "session_ended"

	// Accounts and permissions.
	Setup               Action = "setup"
	InviteCreated       Action = "invite_created"
	InviteRevoked       Action = "invite_revoked"
	InviteAccepted      Action = "invite_accepted"
	PermissionsChanged  Action = "permissions_changed"
	RoleCreated         Action = "role_created"
	RoleChanged         Action = "role_changed"
	RoleDeleted         Action = "role_deleted"
	UserDisabled        Action = "user_disabled"
	UserPasskeysRemoved Action = "user_passkeys_removed"
	UserEnabled         Action = "user_enabled"
	ResetLinkCreated    Action = "reset_link_created"
	PasswordReset       Action = "password_reset"
	PasswordChanged     Action = "password_changed"
	DisplayNameChanged  Action = "display_name_changed"
	LockLifted          Action = "lock_lifted"

	SessionLifetimesChanged Action = "session_lifetimes_changed"
	TwoFactorEnabled        Action = "two_factor_enabled"
	TwoFactorDisabled       Action = "two_factor_disabled"
	RecoveryCodesRenewed    Action = "recovery_codes_renewed"
	PasskeyAdded            Action = "passkey_added"
	PasskeyRemoved          Action = "passkey_removed"

	// Watching and downloading.
	Watch    Action = "watch"
	Download Action = "download"
	Zip      Action = "zip"

	// Resources and share links.
	ResourceSubmitted Action = "resource_submitted"
	ResourceApproved  Action = "resource_approved"
	ResourceRejected  Action = "resource_rejected"
	ReviewUndone      Action = "review_undone"
	ResourceDeleted   Action = "resource_deleted"
	ShareCreated      Action = "share_created"
	ShareRevoked      Action = "share_revoked"
	ShareChanged      Action = "share_changed"
)

// Group is a set of actions the log can be filtered by.
type Group string

const (
	GroupLogins    Group = "logins"
	GroupAccounts  Group = "accounts"
	GroupMedia     Group = "media"
	GroupResources Group = "resources"
)

var groups = map[Group][]Action{
	GroupLogins: {Login, LoginFailed, LoginLocked, Logout, SessionEnded},
	GroupAccounts: {Setup, InviteCreated, InviteRevoked, InviteAccepted, PermissionsChanged, RoleCreated, RoleChanged, RoleDeleted, UserDisabled, UserEnabled, UserPasskeysRemoved, ResetLinkCreated, PasswordReset, PasswordChanged, DisplayNameChanged, LockLifted, SessionLifetimesChanged,
		TwoFactorEnabled, TwoFactorDisabled, RecoveryCodesRenewed, PasskeyAdded, PasskeyRemoved},
	GroupMedia: {Watch, Download, Zip},
	GroupResources: {ResourceSubmitted, ResourceApproved, ResourceRejected, ReviewUndone, ResourceDeleted,
		ShareCreated, ShareRevoked, ShareChanged},
}

// Actions lists every action, in the order of the groups above.
func Actions() []Action {
	var out []Action
	for _, g := range []Group{GroupLogins, GroupAccounts, GroupMedia, GroupResources} {
		out = append(out, groups[g]...)
	}
	return out
}

// Entries are kept for retention; failed sign-ins only for failedRetention,
// as what was typed for a name is sometimes a password.
const (
	retention       = 365 * 24 * time.Hour
	failedRetention = 30 * 24 * time.Hour
)

// Entry is one line of the log.
type Entry struct {
	ID int64
	At time.Time
	// UserID is 0 for a guest with a share link or a failed login.
	UserID  int64
	Actor   string
	IP      string
	Origin  string
	Action  Action
	Subject string
	Detail  Detail
}

// Method is how a login was made, or which step of one failed.
type Method string

// Login methods besides the password.
const (
	MethodPasskey   Method = "passkey"
	MethodTwoFactor Method = "two_factor"
)

// Detail holds what an entry says beyond its subject, as values the web
// client puts into words.
type Detail struct {
	Method     Method `json:"method,omitempty"`
	Episode    string `json:"episode,omitempty"`
	FriendDays int    `json:"friendDays,omitempty"`
	AdminDays  int    `json:"adminDays,omitempty"`
	// Share is the share link a download came through.
	Share int64 `json:"share,omitempty"`
}

// Service writes and reads the log.
type Service struct {
	db  *sql.DB
	now func() time.Time
}

// NewService returns a Service using db.
func NewService(db *sql.DB) *Service {
	return &Service{db: db, now: time.Now}
}

// Record adds an entry. The log never fails the request it describes, so an
// error is only written to hako's own log.
func (s *Service) Record(ctx context.Context, e Entry) {
	var user any
	if e.UserID > 0 {
		user = e.UserID
	}
	_, err := s.db.ExecContext(context.WithoutCancel(ctx),
		`INSERT INTO activity (at, user_id, actor, ip, origin, action, subject, detail) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		s.now().Unix(), user, clip(e.Actor, 64), clip(e.IP, 64), e.Origin, e.Action, clip(e.Subject, 300), encodeDetail(e.Detail))
	if err != nil {
		slog.Error("activity not recorded", "action", e.Action, "err", err)
	}
}

// Filter narrows what List returns.
type Filter struct {
	// UserID 0 means everyone.
	UserID int64
	// Group "" means every action.
	Group Group
	// Share, when not 0, keeps only what came through that share link.
	Share int64
	// Before is the ID to page back from; 0 starts at the newest entry.
	Before int64
	Limit  int
}

// List returns entries newest first.
func (s *Service) List(ctx context.Context, f Filter) ([]Entry, error) {
	var (
		where []string
		args  []any
	)
	if f.UserID > 0 {
		where, args = append(where, "user_id = ?"), append(args, f.UserID)
	}
	if actions, ok := groups[f.Group]; ok {
		where = append(where, "action IN (?"+strings.Repeat(", ?", len(actions)-1)+")")
		for _, a := range actions {
			args = append(args, a)
		}
	}
	if f.Share > 0 {
		where, args = append(where, "json_extract(NULLIF(detail, ''), '$.share') = ?"), append(args, f.Share)
	}
	if f.Before > 0 {
		where, args = append(where, "id < ?"), append(args, f.Before)
	}
	q := `SELECT id, at, COALESCE(user_id, 0), actor, ip, origin, action, subject, detail FROM activity`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 200
	}
	rows, err := s.db.QueryContext(ctx, q+" ORDER BY id DESC LIMIT ?", append(args, f.Limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var (
			e      Entry
			at     int64
			detail string
		)
		if err := rows.Scan(&e.ID, &at, &e.UserID, &e.Actor, &e.IP, &e.Origin, &e.Action, &e.Subject, &detail); err != nil {
			return nil, err
		}
		if detail != "" {
			_ = json.Unmarshal([]byte(detail), &e.Detail)
		}
		e.At = time.Unix(at, 0)
		out = append(out, e)
	}
	return out, rows.Err()
}

// Prune drops entries older than a year, and failed sign-ins older than
// 30 days.
func (s *Service) Prune(ctx context.Context) error {
	now := s.now()
	_, err := s.db.ExecContext(ctx, `DELETE FROM activity WHERE at < ? OR (action IN (?, ?) AND at < ?)`,
		now.Add(-retention).Unix(), LoginFailed, LoginLocked, now.Add(-failedRetention).Unix())
	return err
}

func encodeDetail(d Detail) string {
	if d == (Detail{}) {
		return ""
	}
	b, _ := json.Marshal(d)
	return string(b)
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
