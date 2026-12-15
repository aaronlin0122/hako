package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
)

// AdminUser adds what only the admin sees to User.
type AdminUser struct {
	User
	Roles          []int64 `json:"roles" doc:"The friend's roles besides the base role"`
	QuotaOverride  *int64  `json:"quotaOverride,omitempty" doc:"The friend's own upload quota in place of their roles'; 0 for no limit"`
	ActiveSessions int     `json:"activeSessions" doc:"Devices currently logged in"`
	Passkeys       int     `json:"passkeys" doc:"Passkeys the account can sign in with"`
	UploadedBytes  int64   `json:"uploadedBytes" doc:"What the account uploaded that counts against its quota"`
}

type usersOutput struct {
	Body []AdminUser
}

type userIDInput struct {
	ID int64 `path:"id"`
}

type setRolesInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Roles         []int64 `json:"roles" maxItems:"100" doc:"The friend's roles besides the base role"`
		QuotaOverride *int64  `json:"quotaOverride,omitempty" minimum:"0" doc:"Their own upload quota in place of their roles'; 0 for no limit, left out for their roles'"`
	}
}

type passwordResetOutput struct {
	Body struct {
		Token     string    `json:"token" doc:"Goes into the link /reset/<token>; shown only once"`
		ExpiresAt time.Time `json:"expiresAt"`
	}
}

type invitesOutput struct {
	Body []Invite
}

type createInviteInput struct {
	Body struct {
		Note  string  `json:"note" maxLength:"40" doc:"Only the admin sees this"`
		Roles []int64 `json:"roles" maxItems:"100" doc:"The roles the account made from it gets, besides the base role"`
	}
}

type createInviteOutput struct {
	Body struct {
		Token  string `json:"token" doc:"Goes into the invite link; shown only once"`
		Invite Invite `json:"invite"`
	}
}

type inviteIDInput struct {
	ID int64 `path:"id"`
}

type libraryOutput struct {
	Body Library
}

type setLibraryInput struct {
	Body struct {
		Root string `json:"root" doc:"Absolute path, e.g. D:\\Library"`
	}
}

// recordUser logs an admin action on an account, naming the account.
func (s *server) recordUser(ctx context.Context, action activity.Action, userID int64) {
	name := ""
	if u, err := s.deps.Auth.User(ctx, userID); err == nil {
		name = u.DisplayName
	}
	s.record(ctx, action, name)
}

func (s *server) registerAdmin() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "listUsers",
		Method:      http.MethodGet,
		Path:        "/admin/users",
		Summary:     "Every account",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*usersOutput, error) {
		users, err := s.deps.Auth.ListUsers(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &usersOutput{Body: make([]AdminUser, 0, len(users))}
		for i := range users {
			used, err := s.deps.Resources.UsedBytes(ctx, users[i].ID)
			if err != nil {
				return nil, toHTTP(err)
			}
			out.Body = append(out.Body, AdminUser{User: toUser(&users[i]), ActiveSessions: users[i].ActiveSessions,
				Passkeys: users[i].Passkeys, UploadedBytes: used, Roles: ids(users[i].Roles), QuotaOverride: users[i].QuotaOverride})
		}
		return out, nil
	})

	for _, op := range []struct {
		id, path, summary string
		disabled          bool
	}{
		{"disableUser", "/admin/users/{id}/disable", "Turn a friend's account off and log it out everywhere", true},
		{"enableUser", "/admin/users/{id}/enable", "Turn a friend's account back on", false},
	} {
		huma.Register(s.api, huma.Operation{
			OperationID:   op.id,
			Method:        http.MethodPost,
			Path:          op.path,
			Summary:       op.summary,
			Tags:          tags,
			Middlewares:   admin,
			DefaultStatus: http.StatusNoContent,
		}, func(ctx context.Context, in *userIDInput) (*struct{}, error) {
			if err := s.deps.Auth.SetDisabled(ctx, in.ID, op.disabled); err != nil {
				return nil, toHTTP(err)
			}
			action := activity.UserEnabled
			if op.disabled {
				action = activity.UserDisabled
			}
			s.recordUser(ctx, action, in.ID)
			return nil, nil
		})
	}

	huma.Register(s.api, huma.Operation{
		OperationID:   "removeUserPasskeys",
		Method:        http.MethodDelete,
		Path:          "/admin/users/{id}/passkeys",
		Summary:       "Remove every passkey of an account that may have been taken over",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *userIDInput) (*struct{}, error) {
		if _, err := s.deps.Auth.RemovePasskeys(ctx, in.ID); err != nil {
			return nil, toHTTP(err)
		}
		s.recordUser(ctx, activity.UserPasskeysRemoved, in.ID)
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "setUserRoles",
		Method:      http.MethodPut,
		Path:        "/admin/users/{id}/roles",
		Summary:     "Give a friend roles, in place of the ones they had, and their own upload quota",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *setRolesInput) (*userOutput, error) {
		u, err := s.deps.Auth.SetRoles(ctx, in.ID, in.Body.Roles, in.Body.QuotaOverride)
		if err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.PermissionsChanged, u.DisplayName)
		return &userOutput{Body: toUser(u)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "createPasswordReset",
		Method:        http.MethodPost,
		Path:          "/admin/users/{id}/password-reset",
		Summary:       "Make a one-time link, valid for 24 hours, to set a new password",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *userIDInput) (*passwordResetOutput, error) {
		token, expires, err := s.deps.Auth.CreatePasswordReset(ctx, currentUser(ctx).ID, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		s.recordUser(ctx, activity.ResetLinkCreated, in.ID)
		out := &passwordResetOutput{}
		out.Body.Token, out.Body.ExpiresAt = token, expires
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "listInvites",
		Method:      http.MethodGet,
		Path:        "/admin/invites",
		Summary:     "Invites not yet used, revoked or expired",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*invitesOutput, error) {
		invites, err := s.deps.Auth.PendingInvites(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &invitesOutput{Body: make([]Invite, 0, len(invites))}
		for i := range invites {
			out.Body = append(out.Body, toInvite(&invites[i]))
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "createInvite",
		Method:        http.MethodPost,
		Path:          "/admin/invites",
		Summary:       "Make a one-time invite link valid for 7 days",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createInviteInput) (*createInviteOutput, error) {
		token, inv, err := s.deps.Auth.CreateInvite(ctx, currentUser(ctx).ID, in.Body.Note, in.Body.Roles)
		if err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.InviteCreated, inv.Note)
		out := &createInviteOutput{}
		out.Body.Token = token
		out.Body.Invite = toInvite(inv)
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "revokeInvite",
		Method:        http.MethodDelete,
		Path:          "/admin/invites/{id}",
		Summary:       "Make a pending invite unusable",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *inviteIDInput) (*struct{}, error) {
		note, err := s.deps.Auth.RevokeInvite(ctx, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.InviteRevoked, note)
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "getLibrary",
		Method:      http.MethodGet,
		Path:        "/admin/library",
		Summary:     "The media library root",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*libraryOutput, error) {
		st, err := s.deps.Library.Status(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &libraryOutput{Body: toLibrary(st)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "setLibrary",
		Method:      http.MethodPut,
		Path:        "/admin/library",
		Summary:     "Change the media library root, creating a folder for each kind under it",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *setLibraryInput) (*libraryOutput, error) {
		st, err := s.deps.Library.SetRoot(ctx, in.Body.Root)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &libraryOutput{Body: toLibrary(st)}, nil
	})
}
