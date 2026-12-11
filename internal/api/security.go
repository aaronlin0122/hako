package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/auth"
)

// SessionLifetimes are how many days a login lasts without use.
type SessionLifetimes struct {
	FriendDays int `json:"friendDays" minimum:"1" maximum:"365" doc:"Days a friend stays logged in without visiting"`
	AdminDays  int `json:"adminDays" minimum:"1" maximum:"90" doc:"Days the admin stays logged in without visiting"`
}

type lifetimesOutput struct {
	Body SessionLifetimes
}

type lifetimesInput struct {
	Body SessionLifetimes
}

func (s *server) registerSecurity() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "getSessionLifetimes",
		Method:      http.MethodGet,
		Path:        "/admin/session-lifetimes",
		Summary:     "How long logins last without use",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*lifetimesOutput, error) {
		l, err := s.deps.Auth.Lifetimes(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &lifetimesOutput{Body: SessionLifetimes{FriendDays: l.FriendDays, AdminDays: l.AdminDays}}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "setSessionLifetimes",
		Method:      http.MethodPut,
		Path:        "/admin/session-lifetimes",
		Summary:     "Change how long logins last; open sessions are cut short to match",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *lifetimesInput) (*lifetimesOutput, error) {
		l := auth.Lifetimes{FriendDays: in.Body.FriendDays, AdminDays: in.Body.AdminDays}
		if err := s.deps.Auth.SetLifetimes(ctx, l); err != nil {
			return nil, toHTTP(err)
		}
		u := currentUser(ctx)
		s.recordAs(ctx, u.ID, u.DisplayName, activity.SessionLifetimesChanged, "",
			activity.Detail{FriendDays: l.FriendDays, AdminDays: l.AdminDays})
		return &lifetimesOutput{Body: in.Body}, nil
	})
}
