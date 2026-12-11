package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/update"
)

var errUpdateNotManaged = apperr.New(apperr.Conflict, "update_not_managed")

// Update is what is known about newer versions of hako.
type Update struct {
	Managed       bool       `json:"managed" doc:"hako looks for updates itself (on Windows)"`
	State         string     `json:"state" enum:"idle,downloading,restarting,failed"`
	Current       string     `json:"current" doc:"The running version"`
	Latest        string     `json:"latest" doc:"The newest release; empty before the first check"`
	URL           string     `json:"url" doc:"The newest release's page"`
	Update        bool       `json:"update" doc:"The newest release is newer than this one"`
	TokenSet      bool       `json:"tokenSet" doc:"A GitHub token is kept; the repository is private"`
	TokenNeeded   bool       `json:"tokenNeeded" doc:"GitHub did not show the releases: no token, or it stopped working"`
	TokenExpires  *time.Time `json:"tokenExpires,omitempty" doc:"When the token stops working, if GitHub says"`
	TokenExpiring bool       `json:"tokenExpiring" doc:"The token stops working within two weeks"`
	Done          int64      `json:"done" doc:"Bytes downloaded so far"`
	Total         int64      `json:"total" doc:"Size of the download; 0 when unknown"`
	CheckedAt     *time.Time `json:"checkedAt,omitempty" doc:"When hako last looked for a newer release"`
	Error         *Failure   `json:"error,omitempty" doc:"Why the last update failed"`
}

type updateOutput struct {
	Body Update
}

type tokenInput struct {
	Body struct {
		Token string `json:"token" maxLength:"400" doc:"A fine-grained token that may read hako's contents; empty removes it"`
	}
}

func (s *server) update(ctx context.Context) Update {
	if s.deps.Update == nil {
		return Update{State: update.Idle, Current: s.deps.Version}
	}
	st := s.deps.Update.Status(ctx)
	out := Update{Managed: true, State: st.State, Current: st.Current, Latest: st.Latest, URL: st.URL,
		Update: st.Update, TokenSet: st.TokenSet, TokenNeeded: st.TokenNeeded, TokenExpiring: st.TokenExpiring(time.Now()),
		Done: st.Done, Total: st.Total, Error: failure(st.Error)}
	if !st.CheckedAt.IsZero() {
		out.CheckedAt = &st.CheckedAt
	}
	if !st.TokenExpires.IsZero() {
		out.TokenExpires = &st.TokenExpires
	}
	return out
}

func (s *server) registerUpdate() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "getUpdate",
		Method:      http.MethodGet,
		Path:        "/admin/update",
		Summary:     "The running version, the newest release, and an update under way",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*updateOutput, error) {
		return &updateOutput{Body: s.update(ctx)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "checkUpdate",
		Method:      http.MethodPost,
		Path:        "/admin/update/check",
		Summary:     "Look for a newer release now",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*updateOutput, error) {
		if s.deps.Update == nil {
			return nil, toHTTP(errUpdateNotManaged)
		}
		if err := s.deps.Update.Check(ctx); err != nil {
			return nil, toHTTP(err)
		}
		return &updateOutput{Body: s.update(ctx)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "setUpdateToken",
		Method:      http.MethodPut,
		Path:        "/admin/update/token",
		Summary:     "Keep the GitHub token that lets hako see its private releases, after checking it",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *tokenInput) (*updateOutput, error) {
		if s.deps.Update == nil {
			return nil, toHTTP(errUpdateNotManaged)
		}
		if err := s.deps.Update.SetToken(ctx, in.Body.Token); err != nil {
			return nil, toHTTP(err)
		}
		return &updateOutput{Body: s.update(ctx)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "installUpdate",
		Method:      http.MethodPost,
		Path:        "/admin/update/install",
		Summary:     "Download the newest release in the background, put it in place and restart on it",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*updateOutput, error) {
		if s.deps.Update == nil {
			return nil, toHTTP(errUpdateNotManaged)
		}
		if err := s.deps.Update.Install(ctx); err != nil {
			return nil, toHTTP(err)
		}
		return &updateOutput{Body: s.update(ctx)}, nil
	})
}
