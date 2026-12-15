package api

import (
	"archive/zip"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/resources"
	"github.com/aaronlin0122/hako/internal/share"
)

// A resource's files: downloads, views, the ZIP of them all, and the cover.

type resourceFileInput struct {
	ID     int64 `path:"id"`
	FileID int64 `path:"fileId"`
}

type fileDownloadInput struct {
	ID      int64  `path:"id"`
	FileID  int64  `path:"fileId"`
	View    string `query:"view" enum:"page,thumb,screen,text,traditional" doc:"page: a picture or text file for the page to show; thumb: a picture scaled down for the grid; screen: a picture scaled down for a screen; text: a part of a text file read in charset, as UTF-8; traditional: the same with its Simplified Chinese in Traditional characters. None counts as a download; other files are still saved"`
	Charset string `query:"charset" enum:"utf-8,utf-16le,utf-16be,big5,gbk,shift_jis" default:"utf-8" doc:"What the text file is written in, for view=text and traditional"`
	Part    int    `query:"part" minimum:"0" maximum:"63" doc:"Which megabyte of a text file, from 0, for view=text and traditional; a part holds the characters that start in it"`
}

type coverGetInput struct {
	ID   int64  `path:"id"`
	Size string `query:"size" enum:"full,small" default:"full" doc:"small is scaled down for cards"`
}

type coverInput struct {
	streamInput
	ID int64 `path:"id"`
}

func (s *server) registerResourceFiles() {
	user := huma.Middlewares{s.requireUser}
	tags := []string{"resources"}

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
		r, err := s.deps.Resources.Find(ctx, currentUser(ctx), in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return s.downloadFile(ctx, r, nil, in.FileID, in.View, in.Charset, in.Part)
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
		u := currentUser(ctx)
		r, err := s.deps.Resources.Get(ctx, u, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		if !resources.CanDownload(u, r) {
			return nil, toHTTP(auth.ErrCannotDownload)
		}
		return s.zipResource(ctx, r, nil)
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
		r, err := s.deps.Resources.Find(ctx, currentUser(ctx), in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		if in.Size == "small" {
			return s.coverAt(s.deps.Resources.SmallCoverFile(ctx, r))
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

// downloadFile saves one file of r. With view "page" it sends a picture or
// text file for the page to show (resources.PreviewOf), with "thumb" a
// picture scaled down for the grid, with "screen" one scaled for a screen, with "text" part of a text file read in
// charset and with "traditional" the same in Traditional characters; none
// is counted as a download. A download through a share link counts for the
// link too (via); without one the viewer must be let download.
func (s *server) downloadFile(ctx context.Context, r *resources.Resource, via *share.Link, fileID int64, view, charset string, part int) (*huma.StreamResponse, error) {
	if size, ok := map[string]resources.Size{"thumb": resources.Thumb, "screen": resources.Screen}[view]; ok {
		path, t, err := s.deps.Resources.Scaled(ctx, r, fileID, size)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveFile(path, t, "private, no-cache"), nil
	}
	path, f, err := s.deps.Resources.FilePath(ctx, r, fileID)
	if err != nil {
		return nil, toHTTP(err)
	}
	name := f.Name[strings.LastIndex(f.Name, "/")+1:]
	preview, t := resources.PreviewOf(name)
	if (view == "text" || view == "traditional") && preview == resources.PreviewText {
		text, err := resources.ReadText(ctx, path, charset, part, view == "traditional")
		if err != nil {
			return nil, toHTTP(err)
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			hctx.SetHeader("Content-Type", "text/plain; charset=utf-8")
			hctx.SetHeader("Cache-Control", "private, no-cache")
			_, _ = io.WriteString(hctx.BodyWriter(), text)
		}}, nil
	}
	if view != "" && preview != resources.PreviewNone {
		// no-cache: a file uploaded again under the same name keeps its id,
		// and Last-Modified makes asking again cheap.
		return serveFile(path, t, "private, no-cache"), nil
	}
	if via == nil && !resources.CanDownload(currentUser(ctx), r) {
		return nil, toHTTP(auth.ErrCannotDownload)
	}
	return serveDownload(path, name, func() {
		if s.recordDownload(ctx, activity.Download, r.Title+" / "+f.Name, via) {
			s.deps.Resources.CountDownload(ctx, r.ID)
		}
	}), nil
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

// zipResource streams every file of r as one ZIP.
func (s *server) zipResource(ctx context.Context, r *resources.Resource, via *share.Link) (*huma.StreamResponse, error) {
	if len(r.Files) == 0 {
		return nil, toHTTP(resources.ErrNoFiles)
	}
	entries := make([]zipEntry, 0, len(r.Files))
	for _, f := range r.Files {
		path, _, err := s.deps.Resources.FilePath(ctx, r, f.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		entries = append(entries, zipEntry{path, f.Name})
	}
	return streamZip(r.Title, entries, func() {
		if s.recordDownload(ctx, activity.Zip, r.Title, via) {
			s.deps.Resources.CountDownload(ctx, r.ID)
		}
	})
}

// zipEntry is a file on this computer and its name in a ZIP.
type zipEntry struct{ path, name string }

// streamZip sends entries as one ZIP saved as title.zip, stored without
// compression: videos and most resources are already compressed, and it
// keeps the download as fast as the disk. A file that is gone fails it
// before anything is sent. started is called as a GET begins to send it;
// a HEAD gets the headers alone and is not counted.
func streamZip(title string, entries []zipEntry, started func()) (*huma.StreamResponse, error) {
	for _, e := range entries {
		if _, err := os.Stat(e.path); err != nil {
			slog.Warn("zip download refused", "zip", title, "file", e.name, "err", err)
			return nil, toHTTP(library.ErrFileMissing)
		}
	}
	return &huma.StreamResponse{Body: func(hctx huma.Context) {
		hctx.SetHeader("Content-Type", "application/zip")
		hctx.SetHeader("Content-Disposition", attachment(title+".zip"))
		hctx.SetHeader("Cache-Control", "private, no-cache")
		hctx.SetStatus(http.StatusOK)
		if hctx.Method() != http.MethodGet {
			return
		}
		started()
		var body io.Writer = hctx.BodyWriter()
		if rw, ok := body.(http.ResponseWriter); ok {
			guarded, done := stallGuard(rw)
			defer done()
			body = guarded
		}
		zw := zip.NewWriter(body)
		for _, e := range entries {
			if err := addToZip(zw, e.path, e.name); err != nil {
				zipStopped(title, e.name, err)
			}
		}
		if err := zw.Close(); err != nil {
			zipStopped(title, "", err)
		}
	}}, nil
}

// zipStopped ends a ZIP that failed partway. Its headers are sent, and
// returning would end the response as if it were whole: breaking the
// connection instead makes the browser report the download as failed.
func zipStopped(title, file string, err error) {
	slog.Warn("zip download stopped", "zip", title, "file", file, "err", err)
	panic(http.ErrAbortHandler)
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
