package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/auth"
)

// Role is a 身分組: permissions given to friends. A role only grants.
type Role struct {
	ID          int64       `json:"id"`
	Name        string      `json:"name" doc:"Empty for the base role, which the client words"`
	Base        bool        `json:"base" doc:"The role every friend has"`
	Permissions Permissions `json:"permissions"`
	Members     int         `json:"members" doc:"How many friends have it"`
}

func toRole(r *auth.Role) Role {
	return Role{ID: r.ID, Name: r.Name, Base: r.Base, Permissions: toPermissions(r.Permissions), Members: r.Members}
}

type rolesOutput struct {
	Body []Role
}

type roleOutput struct {
	Body Role
}

type roleBody struct {
	Name        string      `json:"name" maxLength:"30" doc:"Ignored for the base role"`
	Permissions Permissions `json:"permissions"`
}

type createRoleInput struct {
	Body roleBody
}

type updateRoleInput struct {
	ID   int64 `path:"id"`
	Body roleBody
}

type roleIDInput struct {
	ID int64 `path:"id"`
}

// ids is never nil, so that it goes out as an empty list.
func ids(v []int64) []int64 {
	if v == nil {
		return []int64{}
	}
	return v
}

func (s *server) registerRoles() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "listRoles",
		Method:      http.MethodGet,
		Path:        "/admin/roles",
		Summary:     "Every role, the base role first",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*rolesOutput, error) {
		roles, err := s.deps.Auth.Roles(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &rolesOutput{Body: make([]Role, 0, len(roles))}
		for i := range roles {
			out.Body = append(out.Body, toRole(&roles[i]))
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "createRole",
		Method:        http.MethodPost,
		Path:          "/admin/roles",
		Summary:       "Add a role",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createRoleInput) (*roleOutput, error) {
		r, err := s.deps.Auth.CreateRole(ctx, in.Body.Name, in.Body.Permissions.toAuth())
		if err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.RoleCreated, r.Name)
		return &roleOutput{Body: toRole(r)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "updateRole",
		Method:      http.MethodPut,
		Path:        "/admin/roles/{id}",
		Summary:     "Rename a role and change what it grants",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *updateRoleInput) (*roleOutput, error) {
		r, err := s.deps.Auth.UpdateRole(ctx, in.ID, in.Body.Name, in.Body.Permissions.toAuth())
		if err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.RoleChanged, r.Name)
		return &roleOutput{Body: toRole(r)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "deleteRole",
		Method:        http.MethodDelete,
		Path:          "/admin/roles/{id}",
		Summary:       "Take a role away from everyone who has it; not the base role",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *roleIDInput) (*struct{}, error) {
		roles, err := s.deps.Auth.Roles(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		name := ""
		for _, r := range roles {
			if r.ID == in.ID {
				name = r.Name
			}
		}
		if err := s.deps.Auth.DeleteRole(ctx, in.ID); err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.RoleDeleted, name)
		return nil, nil
	})
}
