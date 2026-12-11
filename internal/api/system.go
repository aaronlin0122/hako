package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/netpolicy"
)

type statusOutput struct {
	Body struct {
		Version       string `json:"version"`
		SetupRequired bool   `json:"setupRequired" doc:"No account exists yet"`
		Origin        string `json:"origin" enum:"loopback,lan,tailscale,public" doc:"Where this request comes from"`
		Accent        string `json:"accent" enum:"vermilion,blue,teal,purple,pink" doc:"The accent colour the admin chose"`
		PublicURL     string `json:"publicUrl" doc:"The address friends use, e.g. https://hako.example.com; empty while none is set. Links made for others start with it."`
	}
}

type setupInput struct {
	UserAgent string `header:"User-Agent"`
	Body      struct {
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		Password    string `json:"password"`
		LibraryRoot string `json:"libraryRoot" doc:"Absolute path, e.g. D:\\Library"`
	}
}

type userWithCookieOutput struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
	Body      User
}

func (s *server) registerSystem() {
	huma.Register(s.api, huma.Operation{
		OperationID: "getStatus",
		Method:      http.MethodGet,
		Path:        "/system/status",
		Summary:     "Version and whether first-run setup is needed",
		Tags:        []string{"system"},
	}, func(ctx context.Context, _ *struct{}) (*statusOutput, error) {
		required, err := s.deps.Auth.SetupRequired(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &statusOutput{}
		out.Body.Version = s.deps.Version
		out.Body.SetupRequired = required
		out.Body.Origin = string(reqInfo(ctx).origin)
		out.Body.PublicURL = s.publicURL()
		if out.Body.Accent, err = s.deps.Appearance.Accent(ctx); err != nil {
			return nil, toHTTP(err)
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "setup",
		Method:      http.MethodPost,
		Path:        "/setup",
		Summary:     "Create the admin account and choose the library root (this computer only, once)",
		Tags:        []string{"system"},
	}, func(ctx context.Context, in *setupInput) (*userWithCookieOutput, error) {
		info := reqInfo(ctx)
		if info.origin != netpolicy.Loopback {
			return nil, toHTTP(errSetupLocalOnly)
		}
		required, err := s.deps.Auth.SetupRequired(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		if !required {
			return nil, toHTTP(auth.ErrAlreadySetUp)
		}
		if _, err := s.deps.Library.SetRoot(ctx, in.Body.LibraryRoot); err != nil {
			return nil, toHTTP(err)
		}
		u, err := s.deps.Auth.Setup(ctx, in.Body.Username, in.Body.DisplayName, in.Body.Password)
		if err != nil {
			return nil, toHTTP(err)
		}
		token, err := s.deps.Auth.StartSession(ctx, u.ID, client(ctx, in.UserAgent))
		if err != nil {
			return nil, toHTTP(err)
		}
		s.recordAs(ctx, u.ID, u.DisplayName, activity.Setup, u.Username, activity.Detail{})
		return &userWithCookieOutput{SetCookie: newSessionCookie(token, info.tls), Body: toUser(u)}, nil
	})
}
