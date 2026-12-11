package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/anime"
	"github.com/aaronlin0122/hako/internal/library"
)

// Place is somewhere browsing can start.
type Place struct {
	Kind string `json:"kind" enum:"library,drive"`
	Path string `json:"path"`
}

// BrowseEntry is a folder or file on this computer.
type BrowseEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Dir   bool   `json:"dir"`
	Size  int64  `json:"size" doc:"Bytes; 0 for a folder"`
	Video bool   `json:"video" doc:"A video file the anime import takes"`
}

// Browse is one folder of this computer, or the places to start from.
type Browse struct {
	Path    string        `json:"path" doc:"Empty for the list of places"`
	Parent  string        `json:"parent" doc:"The folder above; empty at the top of a drive"`
	Places  []Place       `json:"places" doc:"Only when path is empty"`
	Entries []BrowseEntry `json:"entries"`
}

type browseInput struct {
	Path string `query:"path" maxLength:"1000" doc:"An absolute path; empty for the places to start from"`
}

type browseOutput struct {
	Body Browse
}

func (s *server) registerBrowse() {
	huma.Register(s.api, huma.Operation{
		OperationID: "browse",
		Method:      http.MethodGet,
		Path:        "/admin/browse",
		Summary:     "List a folder on this computer, to choose what to import",
		Tags:        []string{"admin"},
		Middlewares: huma.Middlewares{s.requireAdmin},
	}, func(ctx context.Context, in *browseInput) (*browseOutput, error) {
		out := &browseOutput{Body: Browse{Places: []Place{}, Entries: []BrowseEntry{}}}
		if in.Path == "" {
			if st, err := s.deps.Library.Status(ctx); err == nil && st.Configured {
				out.Body.Places = append(out.Body.Places, Place{Kind: "library", Path: st.Root})
			}
			for _, d := range library.Drives() {
				out.Body.Places = append(out.Body.Places, Place{Kind: "drive", Path: d})
			}
			return out, nil
		}
		l, err := library.Browse(in.Path)
		if err != nil {
			return nil, toHTTP(err)
		}
		out.Body.Path, out.Body.Parent = l.Path, l.Parent
		for _, e := range l.Entries {
			out.Body.Entries = append(out.Body.Entries, BrowseEntry{Name: e.Name, Path: e.Path, Dir: e.Dir,
				Size: e.Size, Video: !e.Dir && anime.IsVideo(e.Name)})
		}
		return out, nil
	})
}
