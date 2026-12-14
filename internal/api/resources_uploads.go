package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/aaronlin0122/hako/internal/resources"
)

// Uploads into a resource: a file sent in pieces that can resume.

// streamInput takes a request body that may be far larger than memory: it
// is read by the handler, not by huma.
type streamInput struct {
	body io.Reader
	// size is the body's declared length; -1 when not sent.
	size int64
}

func (in *streamInput) Resolve(ctx huma.Context) []error {
	r, w := humago.Unwrap(ctx)
	in.body, in.size = r.Body, r.ContentLength
	if in.size < 0 {
		return []error{&huma.ErrorDetail{Location: "header.Content-Length", Message: "the body's length is required"}}
	}
	// A phone put away mid-send can leave the connection open with nothing
	// coming, and the upload busy, until TCP gives up minutes later.
	stalled := &stallReader{r: r.Body, rc: http.NewResponseController(w)}
	if stalled.renew() == nil {
		in.body = stalled
	}
	return nil
}

// stallWait is how long a body may send nothing before it counts as cut off.
const stallWait = time.Minute

// stallReader ends a body that stops coming as one cut off, keeping the
// read deadline stallWait ahead while bytes arrive.
type stallReader struct {
	r  io.Reader
	rc *http.ResponseController
}

func (s *stallReader) renew() error {
	return s.rc.SetReadDeadline(time.Now().Add(stallWait))
}

func (s *stallReader) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return n, io.ErrUnexpectedEOF
	}
	if n > 0 {
		_ = s.renew()
	}
	return n, err
}

// binaryBody documents a raw request body.
func binaryBody(contentType string) *huma.RequestBody {
	return &huma.RequestBody{Required: true, Content: map[string]*huma.MediaType{
		contentType: {Schema: &huma.Schema{Type: "string", Format: "binary"}},
	}}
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
		// Optional for older pages: empty matches only another empty one.
		Sample string `json:"sample,omitempty" maxLength:"64" doc:"A fingerprint of the file's first and last bytes: an upload is taken up again only by the same file"`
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

func (s *server) registerResourceUploads() {
	user := huma.Middlewares{s.requireUser}
	tags := []string{"resources"}

	huma.Register(s.api, huma.Operation{
		OperationID: "startResourceUpload",
		Method:      http.MethodPost,
		Path:        "/resources/{id}/uploads",
		Summary:     "Start sending a file, or pick up the upload of it already under way",
		Description: "A file of the same name replaces the one in the resource once the last piece is in. An empty file is added at once.",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *startUploadInput) (*uploadOutput, error) {
		up, err := s.deps.Resources.StartUpload(ctx, currentUser(ctx), in.ID, in.Body.Name, in.Body.Size, in.Body.Sample)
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
}
