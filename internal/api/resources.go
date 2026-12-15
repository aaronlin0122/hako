package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/resources"
	"github.com/aaronlin0122/hako/internal/share"
)

// ResourceCard is a resource on the card wall or in a list.
type ResourceCard struct {
	ID           int64      `json:"id"`
	Title        string     `json:"title"`
	Category     string     `json:"category" enum:"software,book,music,other"`
	Status       string     `json:"status" enum:"draft,pending,published,rejected"`
	HasCover     bool       `json:"hasCover"`
	SizeBytes    int64      `json:"sizeBytes"`
	FileCount    int        `json:"fileCount"`
	Downloads    int64      `json:"downloads" doc:"File downloads started from the beginning, and ZIPs"`
	CreatorName  string     `json:"creatorName"`
	Note         string     `json:"note" doc:"The uploader's note to the admin"`
	RejectReason string     `json:"rejectReason"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
	PublishedAt  *time.Time `json:"publishedAt,omitempty"`
	ReviewedAt   *time.Time `json:"reviewedAt,omitempty"`
	MatchedFile  string     `json:"matchedFile,omitempty" doc:"The file whose name a search matched, when its title and description did not"`
	R18          bool       `json:"r18"`
	Manga        bool       `json:"manga" doc:"A friend's manga upload: the admin imports it into the manga library rather than publishing it"`
	Public       bool       `json:"public" doc:"Anyone with its public link opens it, no account needed"`
}

// ResourceFile is one file of a resource.
type ResourceFile struct {
	ID      int64     `json:"id"`
	Name    string    `json:"name" doc:"Path inside the resource, '/'-separated"`
	Size    int64     `json:"size"`
	AddedAt time.Time `json:"addedAt"`
	Preview string    `json:"preview" enum:"none,image,text,audio" doc:"How the page can show it, fetched with view=page"`
}

func toResourceFile(f *resources.File) *ResourceFile {
	preview, _ := resources.PreviewOf(f.Name)
	return &ResourceFile{ID: f.ID, Name: f.Name, Size: f.Size, AddedAt: f.AddedAt, Preview: string(preview)}
}

// ResourceDetail is a resource with its files and what the viewer may do.
type ResourceDetail struct {
	ResourceCard
	Description  string             `json:"description"`
	Files        []ResourceFile     `json:"files"`
	CanEdit      bool               `json:"canEdit"`
	CanEditFiles bool               `json:"canEditFiles"`
	CanDelete    bool               `json:"canDelete"`
	CanShare     bool               `json:"canShare"`
	CanDownload  bool               `json:"canDownload" doc:"The viewer may download the files, not only see them on the page"`
	PublicToken  string             `json:"publicToken,omitempty" doc:"What follows /s/ in its public link; only for the admin, and only while it is public"`
	Unfinished   []UnfinishedUpload `json:"unfinished" doc:"The viewer's uploads to it that stopped part way; empty unless it can take files"`
}

// UnfinishedUpload is an upload that stopped part way: picking the same
// file again goes on from where it stopped, or it can be cancelled.
type UnfinishedUpload struct {
	ID       int64     `json:"id"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Received int64     `json:"received"`
	Expires  time.Time `json:"expires" doc:"When what arrived is thrown away, unless the upload goes on"`
}

// toResourceCard is r as viewer sees it: the uploader's note to the admin
// and the reason it was turned down are for the two of them only.
func toResourceCard(viewer *auth.User, r *resources.Resource) ResourceCard {
	c := ResourceCard{
		ID: r.ID, Title: r.Title, Category: string(r.Category), Status: string(r.Status), HasCover: r.HasCover,
		SizeBytes: r.SizeBytes, FileCount: r.FileCount, Downloads: r.Downloads, CreatorName: r.CreatorName,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, PublishedAt: r.PublishedAt,
		ReviewedAt: r.ReviewedAt, MatchedFile: r.MatchedFile, R18: r.R18, Manga: r.Manga, Public: r.Public,
	}
	if viewer != nil && (viewer.Manages() || viewer.ID == r.CreatedBy) {
		c.Note, c.RejectReason = r.Note, r.RejectReason
	}
	return c
}

func toResourceFiles(files []resources.File) []ResourceFile {
	out := make([]ResourceFile, 0, len(files))
	for _, f := range files {
		out = append(out, *toResourceFile(&f))
	}
	return out
}

func (s *server) resourceDetail(ctx context.Context, r *resources.Resource) (*resourceOutput, error) {
	u := currentUser(ctx)
	edit := resources.CanEdit(u, r)
	out := &resourceOutput{Body: ResourceDetail{
		ResourceCard: toResourceCard(u, r), Description: r.Description, Files: toResourceFiles(r.Files),
		CanEdit:      edit,
		CanDelete:    resources.CanDelete(u, r),
		CanEditFiles: edit && (r.Status == resources.Draft || (u.Manages() && r.Status == resources.Published)),
		CanShare:     resources.CanShare(u, r),
		CanDownload:  resources.CanDownload(u, r),
		Unfinished:   []UnfinishedUpload{},
	}}
	if out.Body.CanEditFiles {
		ups, err := s.deps.Resources.Unfinished(ctx, u, r.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		for _, up := range ups {
			out.Body.Unfinished = append(out.Body.Unfinished, UnfinishedUpload{ID: up.ID, Name: up.Name, Size: up.Size,
				Received: up.Received, Expires: up.Expires})
		}
	}
	if r.Public && u.Manages() {
		l, err := s.deps.Shares.Public(ctx, share.Target{Kind: share.KindResource, ID: r.ID})
		if err != nil {
			return nil, toHTTP(err)
		}
		if l != nil {
			out.Body.PublicToken = l.Token
		}
	}
	return out, nil
}

func toResourceCards(viewer *auth.User, list []resources.Resource) []ResourceCard {
	out := make([]ResourceCard, 0, len(list))
	for i := range list {
		out = append(out, toResourceCard(viewer, &list[i]))
	}
	return out
}

// CategoryCounts holds the number of published resources per category.
type CategoryCounts struct {
	Software int `json:"software"`
	Book     int `json:"book"`
	Music    int `json:"music"`
	Other    int `json:"other"`
}

type listResourcesInput struct {
	Category string `query:"category" enum:"software,book,music,other" doc:"Empty for every category"`
	Q        string `query:"q" maxLength:"100"`
	Sort     string `query:"sort" enum:"newest,popular,title" default:"newest" doc:"Newest first, most downloaded first, or by title"`
}

type listResourcesOutput struct {
	Body struct {
		Resources []ResourceCard `json:"resources"`
		Counts    CategoryCounts `json:"counts"`
		MyPending int            `json:"myPending" doc:"The viewer's uploads waiting for review"`
	}
}

type myResourcesOutput struct {
	Body struct {
		Resources  []ResourceCard `json:"resources"`
		UsedBytes  int64          `json:"usedBytes"`
		QuotaBytes int64          `json:"quotaBytes" doc:"0 means no limit"`
	}
}

// ResourceFields are what the uploader fills in.
type ResourceFields struct {
	Title       string `json:"title" minLength:"1" maxLength:"100"`
	Category    string `json:"category" enum:"software,book,music,other"`
	Description string `json:"description" maxLength:"5000"`
	Note        string `json:"note" maxLength:"200" doc:"Shown to the admin when reviewing"`
	R18         bool   `json:"r18" doc:"Hidden from those who may not see R18"`
	Manga       bool   `json:"manga,omitempty" doc:"Start a manga upload, for the admin to import into the manga library; its category is ignored. Read only when it is made"`
}

func (f ResourceFields) details() resources.Details {
	return resources.Details{Title: f.Title, Category: resources.Category(f.Category), Description: f.Description,
		Note: f.Note, R18: f.R18, Manga: f.Manga}
}

type resourceFieldsInput struct {
	Body ResourceFields
}

type resourceIDInput struct {
	ID int64 `path:"id"`
}

type updateResourceInput struct {
	ID   int64 `path:"id"`
	Body ResourceFields
}

type resourceOutput struct {
	Body ResourceDetail
}

func (s *server) registerResources() {
	user := huma.Middlewares{s.requireUser}
	tags := []string{"resources"}

	huma.Register(s.api, huma.Operation{
		OperationID: "listResources",
		Method:      http.MethodGet,
		Path:        "/resources",
		Summary:     "Published resources, newest first",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *listResourcesInput) (*listResourcesOutput, error) {
		w, err := s.deps.Resources.List(ctx, currentUser(ctx), resources.Category(in.Category), in.Q, resources.Sort(in.Sort))
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &listResourcesOutput{}
		out.Body.Resources = toResourceCards(currentUser(ctx), w.Resources)
		out.Body.Counts = CategoryCounts{Software: w.Counts[resources.Software], Book: w.Counts[resources.Book],
			Music: w.Counts[resources.Music], Other: w.Counts[resources.Other]}
		out.Body.MyPending = w.MyPending
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "myResources",
		Method:      http.MethodGet,
		Path:        "/resources/mine",
		Summary:     "The viewer's own resources and upload quota",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, _ *struct{}) (*myResourcesOutput, error) {
		u := currentUser(ctx)
		list, used, err := s.deps.Resources.Mine(ctx, u)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &myResourcesOutput{}
		out.Body.Resources = toResourceCards(currentUser(ctx), list)
		out.Body.UsedBytes = used
		if !u.IsAdmin() {
			out.Body.QuotaBytes = u.UploadQuotaBytes
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "createResource",
		Method:        http.MethodPost,
		Path:          "/resources",
		Summary:       "Start a draft to upload files to",
		Tags:          tags,
		Middlewares:   user,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *resourceFieldsInput) (*resourceOutput, error) {
		u := currentUser(ctx)
		r, err := s.deps.Resources.Create(ctx, u, in.Body.details())
		if err != nil {
			return nil, toHTTP(err)
		}
		return s.resourceDetail(ctx, r)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "getResource",
		Method:      http.MethodGet,
		Path:        "/resources/{id}",
		Summary:     "A resource with its files",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *resourceIDInput) (*resourceOutput, error) {
		u := currentUser(ctx)
		r, err := s.deps.Resources.Get(ctx, u, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return s.resourceDetail(ctx, r)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "updateResource",
		Method:      http.MethodPut,
		Path:        "/resources/{id}",
		Summary:     "Change a resource's name, category, description or note",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *updateResourceInput) (*resourceOutput, error) {
		u := currentUser(ctx)
		if _, err := s.deps.Resources.Update(ctx, u, in.ID, in.Body.details()); err != nil {
			return nil, toHTTP(err)
		}
		r, err := s.deps.Resources.Get(ctx, u, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return s.resourceDetail(ctx, r)
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "deleteResource",
		Method:        http.MethodDelete,
		Path:          "/resources/{id}",
		Summary:       "Delete a resource; its folder is kept in the trash for 30 days",
		Tags:          tags,
		Middlewares:   user,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *resourceIDInput) (*struct{}, error) {
		title := s.resourceTitle(ctx, in.ID)
		if err := s.deps.Resources.Delete(ctx, currentUser(ctx), in.ID); err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.ResourceDeleted, title)
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "submitResource",
		Method:      http.MethodPost,
		Path:        "/resources/{id}/submit",
		Summary:     "Finish a draft: published at once for the admin, sent for review otherwise",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *resourceIDInput) (*resourceOutput, error) {
		u := currentUser(ctx)
		if _, err := s.deps.Resources.Submit(ctx, u, in.ID); err != nil {
			return nil, toHTTP(err)
		}
		r, err := s.deps.Resources.Get(ctx, u, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.ResourceSubmitted, r.Title)
		return s.resourceDetail(ctx, r)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "setResourcePublic",
		Method:      http.MethodPut,
		Path:        "/resources/{id}/public",
		Summary:     "Make a published resource public, with a lasting link anyone with the address opens, or private again",
		Tags:        tags,
		Middlewares: huma.Middlewares{s.requireAdmin},
	}, func(ctx context.Context, in *setPublicInput) (*resourceOutput, error) {
		u := currentUser(ctx)
		if _, err := s.deps.Resources.SetPublic(ctx, u, in.ID, in.Body.Public); err != nil {
			return nil, toHTTP(err)
		}
		r, err := s.deps.Resources.Get(ctx, u, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return s.resourceDetail(ctx, r)
	})
}

type setPublicInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Public bool `json:"public"`
	}
}
