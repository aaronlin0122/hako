package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

// InboxEntry is a file or folder put into the library by hand, waiting to
// be sorted.
type InboxEntry struct {
	Path       string    `json:"path" doc:"Relative to the library root, '/'-separated"`
	Source     string    `json:"source" doc:"Full path, for the import"`
	Kind       string    `json:"kind" enum:"anime,manga,resource"`
	Category   string    `json:"category,omitempty" enum:"software,book,music,other" doc:"The category folder it was put in"`
	IsDir      bool      `json:"isDir"`
	Files      int       `json:"files"`
	Size       int64     `json:"size"`
	ModifiedAt time.Time `json:"modifiedAt"`
	Settling   bool      `json:"settling" doc:"Something in it changed within the last minute: it may still be copying"`
	More       bool      `json:"more" doc:"A folder with very many files was only read in part; files and size count that part"`
	Skipped    bool      `json:"skipped"`
}

type inboxOutput struct {
	Body struct {
		Entries []InboxEntry `json:"entries"`
	}
}

type inboxSkipInput struct {
	Body struct {
		Path    string `json:"path" minLength:"1" maxLength:"1000"`
		Skipped bool   `json:"skipped"`
	}
}

func (s *server) registerInbox() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "listInbox",
		Method:      http.MethodGet,
		Path:        "/admin/inbox",
		Summary:     "What was put into the anime, manga and category folders by hand",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*inboxOutput, error) {
		list, err := s.deps.Inbox.List(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &inboxOutput{}
		out.Body.Entries = make([]InboxEntry, 0, len(list))
		for _, e := range list {
			out.Body.Entries = append(out.Body.Entries, InboxEntry{
				Path: e.Path, Source: e.Source, Kind: string(e.Kind), Category: string(e.Category), IsDir: e.IsDir,
				Files: e.Files, Size: e.Size, ModifiedAt: e.ModifiedAt, Settling: e.Settling, Skipped: e.Skipped, More: e.More,
			})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "skipInboxEntry",
		Method:        http.MethodPut,
		Path:          "/admin/inbox/skipped",
		Summary:       "Leave an entry out of 待整理, or put it back",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *inboxSkipInput) (*struct{}, error) {
		if err := s.deps.Inbox.Skip(ctx, in.Body.Path, in.Body.Skipped); err != nil {
			return nil, toHTTP(err)
		}
		return nil, nil
	})
}
