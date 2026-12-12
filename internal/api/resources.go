package api

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/resources"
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
}

// ResourceFile is one file of a resource.
type ResourceFile struct {
	ID      int64     `json:"id"`
	Name    string    `json:"name" doc:"Path inside the resource, '/'-separated"`
	Size    int64     `json:"size"`
	AddedAt time.Time `json:"addedAt"`
	Preview string    `json:"preview" enum:"none,image,text" doc:"How the page can show it, fetched with view=true"`
}

func toResourceFile(f *resources.File) *ResourceFile {
	preview, _ := resources.PreviewOf(f.Name)
	return &ResourceFile{ID: f.ID, Name: f.Name, Size: f.Size, AddedAt: f.AddedAt, Preview: string(preview)}
}

// ResourceDetail is a resource with its files and what the viewer may do.
type ResourceDetail struct {
	ResourceCard
	Description  string         `json:"description"`
	Files        []ResourceFile `json:"files"`
	CanEdit      bool           `json:"canEdit"`
	CanEditFiles bool           `json:"canEditFiles"`
	CanShare     bool           `json:"canShare"`
}

func toResourceCard(r *resources.Resource) ResourceCard {
	return ResourceCard{
		ID: r.ID, Title: r.Title, Category: string(r.Category), Status: string(r.Status), HasCover: r.HasCover,
		SizeBytes: r.SizeBytes, FileCount: r.FileCount, Downloads: r.Downloads, CreatorName: r.CreatorName, Note: r.Note,
		RejectReason: r.RejectReason, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, PublishedAt: r.PublishedAt,
		ReviewedAt: r.ReviewedAt, MatchedFile: r.MatchedFile,
	}
}

func toResourceFiles(files []resources.File) []ResourceFile {
	out := make([]ResourceFile, 0, len(files))
	for _, f := range files {
		out = append(out, *toResourceFile(&f))
	}
	return out
}

func toResourceDetail(u *auth.User, r *resources.Resource) ResourceDetail {
	edit := u.IsAdmin() || (u.ID == r.CreatedBy && r.Status != resources.Published)
	return ResourceDetail{
		ResourceCard: toResourceCard(r), Description: r.Description, Files: toResourceFiles(r.Files),
		CanEdit:      edit,
		CanEditFiles: edit && (r.Status == resources.Draft || (u.IsAdmin() && r.Status == resources.Published)),
		CanShare:     resources.CanShare(u, r),
	}
}

func toResourceCards(list []resources.Resource) []ResourceCard {
	out := make([]ResourceCard, 0, len(list))
	for i := range list {
		out = append(out, toResourceCard(&list[i]))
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
}

func (f ResourceFields) details() resources.Details {
	return resources.Details{Title: f.Title, Category: resources.Category(f.Category), Description: f.Description,
		Note: f.Note}
}

type resourceFieldsInput struct {
	Body ResourceFields
}

type resourceIDInput struct {
	ID int64 `path:"id"`
}

type coverGetInput struct {
	ID   int64  `path:"id"`
	Size string `query:"size" enum:"full,small" default:"full" doc:"small is scaled down for cards"`
}

type updateResourceInput struct {
	ID   int64 `path:"id"`
	Body ResourceFields
}

type resourceOutput struct {
	Body ResourceDetail
}

type resourceFileInput struct {
	ID     int64 `path:"id"`
	FileID int64 `path:"fileId"`
}

type fileDownloadInput struct {
	ID     int64 `path:"id"`
	FileID int64 `path:"fileId"`
	View   bool  `query:"view" doc:"Send a picture or text file for the page to show; other files are still saved"`
}

// streamInput takes a request body that may be far larger than memory: it
// is read by the handler, not by huma.
type streamInput struct {
	body io.Reader
	// size is the body's declared length; -1 when not sent.
	size int64
}

func (in *streamInput) Resolve(ctx huma.Context) []error {
	r, _ := humago.Unwrap(ctx)
	in.body, in.size = r.Body, r.ContentLength
	if in.size < 0 {
		return []error{&huma.ErrorDetail{Location: "header.Content-Length", Message: "the body's length is required"}}
	}
	return nil
}

// ResourceUpload is a file on its way into a resource.
type ResourceUpload struct {
	ID       int64         `json:"id"`
	Name     string        `json:"name"`
	Size     int64         `json:"size"`
	Received int64         `json:"received" doc:"Bytes stored so far; the next piece starts here"`
	File     *ResourceFile `json:"file,omitempty" doc:"Set once the last piece is in"`
}

func toResourceUpload(up *resources.Upload) ResourceUpload {
	out := ResourceUpload{ID: up.ID, Name: up.Name, Size: up.Size, Received: up.Received}
	if up.File != nil {
		out.File = toResourceFile(up.File)
	}
	return out
}

type startUploadInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Name string `json:"name" minLength:"1" maxLength:"400" doc:"Path inside the resource, '/'-separated"`
		Size int64  `json:"size" minimum:"0"`
	}
}

type uploadIDInput struct {
	ID       int64 `path:"id"`
	UploadID int64 `path:"uploadId"`
}

type chunkInput struct {
	streamInput
	ID       int64 `path:"id"`
	UploadID int64 `path:"uploadId"`
	Offset   int64 `query:"offset" required:"true" minimum:"0" doc:"Where this piece starts in the file"`
}

type uploadOutput struct {
	Body ResourceUpload
}

type coverInput struct {
	streamInput
	ID int64 `path:"id"`
}

// binaryBody documents a raw request body.
func binaryBody(contentType string) *huma.RequestBody {
	return &huma.RequestBody{Required: true, Content: map[string]*huma.MediaType{
		contentType: {Schema: &huma.Schema{Type: "string", Format: "binary"}},
	}}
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
		out.Body.Resources = toResourceCards(w.Resources)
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
		out.Body.Resources = toResourceCards(list)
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
		return &resourceOutput{Body: toResourceDetail(u, r)}, nil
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
		return &resourceOutput{Body: toResourceDetail(u, r)}, nil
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
		return &resourceOutput{Body: toResourceDetail(u, r)}, nil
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
		return &resourceOutput{Body: toResourceDetail(u, r)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "startResourceUpload",
		Method:      http.MethodPost,
		Path:        "/resources/{id}/uploads",
		Summary:     "Start sending a file, or pick up the upload of it already under way",
		Description: "A file of the same name replaces the one in the resource once the last piece is in. An empty file is added at once.",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *startUploadInput) (*uploadOutput, error) {
		up, err := s.deps.Resources.StartUpload(ctx, currentUser(ctx), in.ID, in.Body.Name, in.Body.Size)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &uploadOutput{Body: toResourceUpload(up)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "getResourceUpload",
		Method:      http.MethodGet,
		Path:        "/resources/{id}/uploads/{uploadId}",
		Summary:     "How much of an upload has arrived",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *uploadIDInput) (*uploadOutput, error) {
		up, err := s.deps.Resources.UploadStatus(ctx, currentUser(ctx), in.ID, in.UploadID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &uploadOutput{Body: toResourceUpload(up)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "sendResourceUploadPiece",
		Method:      http.MethodPut,
		Path:        "/resources/{id}/uploads/{uploadId}",
		Summary:     "Send the next piece of an upload",
		Description: fmt.Sprintf("The piece must start where the upload stopped, at most %d MiB.", resources.MaxChunk>>20),
		Tags:        tags,
		Middlewares: user,
		RequestBody: binaryBody("application/octet-stream"),
	}, func(ctx context.Context, in *chunkInput) (*uploadOutput, error) {
		s.touch(ctx, "upload")
		up, err := s.deps.Resources.WriteChunk(ctx, currentUser(ctx), in.ID, in.UploadID, in.Offset, in.size, in.body)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &uploadOutput{Body: toResourceUpload(up)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "cancelResourceUpload",
		Method:        http.MethodDelete,
		Path:          "/resources/{id}/uploads/{uploadId}",
		Summary:       "Stop an upload and throw away what arrived",
		Tags:          tags,
		Middlewares:   user,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *uploadIDInput) (*struct{}, error) {
		if err := s.deps.Resources.CancelUpload(ctx, currentUser(ctx), in.ID, in.UploadID); err != nil {
			return nil, toHTTP(err)
		}
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "deleteResourceFile",
		Method:        http.MethodDelete,
		Path:          "/resources/{id}/files/{fileId}",
		Summary:       "Delete one file of a resource",
		Tags:          tags,
		Middlewares:   user,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *resourceFileInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Resources.RemoveFile(ctx, currentUser(ctx), in.ID, in.FileID))
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "downloadResourceFile",
		Method:      http.MethodGet,
		Path:        "/resources/{id}/files/{fileId}",
		Summary:     "Download one file, with Range support for resuming",
		Tags:        tags,
		Middlewares: user,
		Responses:   binaryResponse("application/octet-stream"),
	}, func(ctx context.Context, in *fileDownloadInput) (*huma.StreamResponse, error) {
		r, err := s.deps.Resources.Get(ctx, currentUser(ctx), in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return s.downloadFile(ctx, r, in.FileID, in.View)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "downloadResourceZip",
		Method:      http.MethodGet,
		Path:        "/resources/{id}/zip",
		Summary:     "Every file of a resource in one ZIP",
		Tags:        tags,
		Middlewares: user,
		Responses:   binaryResponse("application/zip"),
	}, func(ctx context.Context, in *resourceIDInput) (*huma.StreamResponse, error) {
		r, err := s.deps.Resources.Get(ctx, currentUser(ctx), in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return s.zipResource(ctx, r)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "resourceCover",
		Method:      http.MethodGet,
		Path:        "/resources/{id}/cover",
		Summary:     "The resource's cover image",
		Tags:        tags,
		Middlewares: user,
		Responses:   binaryResponse("image/jpeg"),
	}, func(ctx context.Context, in *coverGetInput) (*huma.StreamResponse, error) {
		r, err := s.deps.Resources.Get(ctx, currentUser(ctx), in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		if in.Size == "small" {
			return s.coverAt(s.deps.Resources.SmallCoverFile(r))
		}
		return s.cover(r)
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "setResourceCover",
		Method:        http.MethodPut,
		Path:          "/resources/{id}/cover",
		Summary:       "Replace the cover with a JPEG, PNG or WebP image up to 10 MB",
		Tags:          tags,
		Middlewares:   user,
		DefaultStatus: http.StatusNoContent,
		RequestBody:   binaryBody("image/*"),
	}, func(ctx context.Context, in *coverInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Resources.SetCover(ctx, currentUser(ctx), in.ID, in.body))
	})
}

// downloadFile saves one file of r, or with view sends a picture or text
// file for the page to show (resources.PreviewOf), which is not counted as
// a download.
func (s *server) downloadFile(ctx context.Context, r *resources.Resource, fileID int64, view bool) (*huma.StreamResponse, error) {
	path, f, err := s.deps.Resources.FilePath(ctx, r, fileID)
	if err != nil {
		return nil, toHTTP(err)
	}
	name := f.Name[strings.LastIndex(f.Name, "/")+1:]
	if preview, t := resources.PreviewOf(name); view && preview != resources.PreviewNone {
		// no-cache: a file uploaded again under the same name keeps its id,
		// and Last-Modified makes asking again cheap.
		return serveFile(path, t, "private, no-cache"), nil
	}
	inner := serveFile(path, "application/octet-stream", "private, no-cache")
	return &huma.StreamResponse{Body: func(hctx huma.Context) {
		// A resumed download asks for a later range: count only the start.
		if rng := hctx.Header("Range"); rng == "" || strings.HasPrefix(rng, "bytes=0-") {
			s.record(ctx, activity.Download, r.Title+" / "+f.Name)
			s.deps.Resources.CountDownload(ctx, r.ID)
		}
		hctx.SetHeader("Content-Disposition", attachment(name))
		inner.Body(hctx)
	}}, nil
}

func (s *server) cover(r *resources.Resource) (*huma.StreamResponse, error) {
	return s.coverAt(s.deps.Resources.CoverFile(r))
}

func (s *server) coverAt(path string, err error) (*huma.StreamResponse, error) {
	if err != nil {
		return nil, toHTTP(err)
	}
	return serveFile(path, resources.CoverType(path), "private, no-cache"), nil
}

// zipResource streams every file of r as one ZIP, stored without
// compression: most resources are already compressed, and it keeps the
// download as fast as the disk.
func (s *server) zipResource(ctx context.Context, r *resources.Resource) (*huma.StreamResponse, error) {
	if len(r.Files) == 0 {
		return nil, toHTTP(resources.ErrNoFiles)
	}
	type entry struct{ path, name string }
	entries := make([]entry, 0, len(r.Files))
	for _, f := range r.Files {
		path, _, err := s.deps.Resources.FilePath(ctx, r, f.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		entries = append(entries, entry{path, f.Name})
	}
	title := r.Title
	s.record(ctx, activity.Zip, title)
	s.deps.Resources.CountDownload(ctx, r.ID)
	return &huma.StreamResponse{Body: func(hctx huma.Context) {
		hctx.SetHeader("Content-Type", "application/zip")
		hctx.SetHeader("Content-Disposition", attachment(title+".zip"))
		hctx.SetHeader("Cache-Control", "private, no-cache")
		hctx.SetStatus(http.StatusOK)
		zw := zip.NewWriter(hctx.BodyWriter())
		for _, e := range entries {
			if err := addToZip(zw, e.path, e.name); err != nil {
				// Headers are sent: all that is left is to stop, so the
				// browser reports the download as failed.
				slog.Warn("zip download stopped", "resource", r.ID, "file", e.name, "err", err)
				return
			}
		}
		if err := zw.Close(); err != nil {
			slog.Warn("zip download stopped", "resource", r.ID, "err", err)
		}
	}}, nil
}

func addToZip(zw *zip.Writer, path, name string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: fi.ModTime()})
	if err != nil {
		return err
	}
	_, err = io.Copy(w, f)
	return err
}

// attachment is a Content-Disposition that saves the response as name,
// spelled for old browsers too.
func attachment(name string) string {
	ascii := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	return `attachment; filename="` + ascii + `"; filename*=UTF-8''` + url.PathEscape(name)
}
