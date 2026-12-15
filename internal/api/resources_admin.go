package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/place"
	"github.com/aaronlin0122/hako/internal/resources"
)

// ReviewItem is an upload waiting for the admin, with its files.
type ReviewItem struct {
	ResourceCard
	Description string         `json:"description"`
	Files       []ResourceFile `json:"files"`
	MangaSource string         `json:"mangaSource,omitempty" doc:"For a manga upload in the staging folder: its folder, to import from"`
	MangaHere   string         `json:"mangaHere,omitempty" doc:"For a manga upload in the friend's folder: its folder in the library, to make a series where it is"`
}

type reviewsOutput struct {
	Body struct {
		Pending      []ReviewItem   `json:"pending"`
		Recent       []ResourceCard `json:"recent" doc:"Recent decisions, newest first"`
		StagingBytes int64          `json:"stagingBytes" doc:"Space unpublished uploads take"`
		FreeBytes    uint64         `json:"freeBytes"`
	}
}

type rejectInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Reason string `json:"reason" maxLength:"200" doc:"Shown to the uploader"`
	}
}

type resourcePreviewInput struct {
	Body struct {
		Source string `json:"source" minLength:"1" doc:"A file or folder on this computer"`
	}
}

type resourcePreviewOutput struct {
	Body struct {
		Title      string `json:"title" doc:"The source's own name"`
		FileCount  int    `json:"fileCount"`
		TotalBytes int64  `json:"totalBytes"`
		SameVolume bool   `json:"sameVolume"`
		Linkable   bool   `json:"linkable"`
		InLibrary  bool   `json:"inLibrary" doc:"The source is already in the library: it can only be moved"`
		FreeBytes  uint64 `json:"freeBytes"`
	}
}

type resourceImportInput struct {
	Body struct {
		Source string `json:"source" minLength:"1" doc:"A file or folder on this computer"`
		Mode   string `json:"mode" enum:"link,copy,move"`
		ResourceFields
	}
}

type resourceImportOutput struct {
	Body struct {
		ResourceID int64 `json:"resourceId"`
		JobID      int64 `json:"jobId"`
	}
}

// resourceTitle names a resource the viewer may see, for the access log.
func (s *server) resourceTitle(ctx context.Context, id int64) string {
	if r, err := s.deps.Resources.Get(ctx, currentUser(ctx), id); err == nil {
		return r.Title
	}
	return ""
}

func (s *server) registerResourcesAdmin() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "listReviews",
		Method:      http.MethodGet,
		Path:        "/admin/reviews",
		Summary:     "Uploads waiting for review and recent decisions",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*reviewsOutput, error) {
		rev, err := s.deps.Resources.Reviews(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &reviewsOutput{}
		mangaUploads, err := s.deps.Resources.MangaUploads(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		out.Body.Pending = make([]ReviewItem, 0, len(rev.Pending))
		for i := range rev.Pending {
			r := &rev.Pending[i]
			out.Body.Pending = append(out.Body.Pending, ReviewItem{
				ResourceCard: toResourceCard(currentUser(ctx), r), Description: r.Description, Files: toResourceFiles(r.Files),
			})
			item := &out.Body.Pending[len(out.Body.Pending)-1]
			if here := r.InFriendFolder(); r.Manga && here != "" {
				item.MangaHere = here
			} else {
				item.MangaSource = mangaUploads[r.ID]
			}
		}
		out.Body.Recent = toResourceCards(currentUser(ctx), rev.Recent)
		out.Body.StagingBytes, out.Body.FreeBytes = rev.StagingBytes, rev.FreeBytes
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "approveResource",
		Method:        http.MethodPost,
		Path:          "/admin/reviews/{id}/approve",
		Summary:       "Publish an upload",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *resourceIDInput) (*struct{}, error) {
		title := s.resourceTitle(ctx, in.ID)
		if err := s.deps.Resources.Approve(ctx, currentUser(ctx), in.ID); err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.ResourceApproved, title)
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "rejectResource",
		Method:        http.MethodPost,
		Path:          "/admin/reviews/{id}/reject",
		Summary:       "Turn an upload down; it is deleted after 7 days",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *rejectInput) (*struct{}, error) {
		title := s.resourceTitle(ctx, in.ID)
		if err := s.deps.Resources.Reject(ctx, currentUser(ctx), in.ID, in.Body.Reason); err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.ResourceRejected, title)
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "undoReview",
		Method:        http.MethodPost,
		Path:          "/admin/reviews/{id}/undo",
		Summary:       "Put a decision from the last 7 days back in review",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *resourceIDInput) (*struct{}, error) {
		title := s.resourceTitle(ctx, in.ID)
		if err := s.deps.Resources.Undo(ctx, in.ID); err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.ReviewUndone, title)
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "previewResourceImport",
		Method:      http.MethodPost,
		Path:        "/admin/resources/preview",
		Summary:     "What importing a file or folder as a resource would take",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *resourcePreviewInput) (*resourcePreviewOutput, error) {
		p, err := s.deps.Resources.PreviewImport(ctx, in.Body.Source)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &resourcePreviewOutput{}
		b := &out.Body
		b.Title, b.FileCount, b.TotalBytes = p.Title, p.FileCount, p.TotalBytes
		b.SameVolume, b.Linkable, b.InLibrary, b.FreeBytes = p.SameVolume, p.Linkable, p.InLibrary, p.FreeBytes
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "importResource",
		Method:        http.MethodPost,
		Path:          "/admin/resources/import",
		Summary:       "Publish a file or folder on this computer as a resource",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, in *resourceImportInput) (*resourceImportOutput, error) {
		id, job, err := s.deps.Resources.StartImport(ctx, currentUser(ctx), resources.ImportRequest{
			Source: in.Body.Source, Mode: place.Mode(in.Body.Mode), Details: in.Body.details(),
		})
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &resourceImportOutput{}
		out.Body.ResourceID, out.Body.JobID = id, job
		return out, nil
	})
}
