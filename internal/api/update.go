package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/update"
)

// Update is what is known about newer versions of hako.
type Update struct {
	Managed     bool       `json:"managed" doc:"hako looks for updates itself (on Windows)"`
	State       string     `json:"state" enum:"idle,downloading,restarting,failed"`
	Current     string     `json:"current" doc:"The running version"`
	Latest      string     `json:"latest" doc:"The newest release; empty before the first check"`
	URL         string     `json:"url" doc:"The newest release's page"`
	Update      bool       `json:"update" doc:"The newest release is newer than this one"`
	Installable bool       `json:"installable" doc:"hako can install it itself: it runs as the Windows service"`
	Done        int64      `json:"done" doc:"Bytes downloaded so far"`
	Total       int64      `json:"total" doc:"Size of the download; 0 when unknown"`
	CheckedAt   *time.Time `json:"checkedAt,omitempty" doc:"When hako last looked for a newer release"`
	Error       *Failure   `json:"error,omitempty" doc:"Why the last update failed"`
}

type updateOutput struct {
	Body Update
}

func (s *server) update() Update {
	if s.deps.Update == nil {
		return Update{State: update.Idle, Current: s.deps.Version}
	}
	st := s.deps.Update.Status()
	out := Update{Managed: true, State: st.State, Current: st.Current, Latest: st.Latest, URL: st.URL,
		Update: st.Update, Installable: st.Installable, Done: st.Done, Total: st.Total, Error: failure(st.Error)}
	if !st.CheckedAt.IsZero() {
		out.CheckedAt = &st.CheckedAt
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
		return &updateOutput{Body: s.update()}, nil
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
			return nil, toHTTP(update.ErrNotInstallable)
		}
		if err := s.deps.Update.Check(ctx); err != nil {
			return nil, toHTTP(err)
		}
		return &updateOutput{Body: s.update()}, nil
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
			return nil, toHTTP(update.ErrNotInstallable)
		}
		if err := s.deps.Update.Install(ctx); err != nil {
			return nil, toHTTP(err)
		}
		return &updateOutput{Body: s.update()}, nil
	})
}
