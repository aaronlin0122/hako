package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/ffmpeg"
)

var errFFmpegNotManaged = apperr.New(apperr.Conflict, "ffmpeg_not_managed")

// FFmpeg is the state of the ffmpeg programs that play and analyse episodes.
type FFmpeg struct {
	Managed   bool       `json:"managed" doc:"hako downloads and updates ffmpeg itself (on Windows); otherwise it uses what is installed"`
	State     string     `json:"state" enum:"missing,downloading,ready,failed"`
	Version   string     `json:"version" doc:"As ffmpeg names it, e.g. n9.1-3-gabc1234; empty when unknown"`
	Done      int64      `json:"done" doc:"Bytes downloaded so far"`
	Total     int64      `json:"total" doc:"Size of the download; 0 when unknown"`
	Update    bool       `json:"update" doc:"A newer build is out"`
	CheckedAt *time.Time `json:"checkedAt,omitempty" doc:"When hako last looked for a newer build"`
	Error     *Failure   `json:"error,omitempty" doc:"Why the last download failed"`
}

type ffmpegOutput struct {
	Body FFmpeg
}

func (s *server) ffmpeg() FFmpeg {
	if s.deps.FFmpeg == nil {
		state := ffmpeg.Missing
		if s.deps.Anime.HasTools() {
			state = ffmpeg.Ready
		}
		return FFmpeg{State: state}
	}
	st := s.deps.FFmpeg.Status()
	out := FFmpeg{Managed: true, State: st.State, Version: st.Version, Done: st.Done, Total: st.Total,
		Update: st.Update, Error: failure(st.Error)}
	if !st.CheckedAt.IsZero() {
		out.CheckedAt = &st.CheckedAt
	}
	return out
}

func (s *server) registerFFmpeg() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "getFFmpeg",
		Method:      http.MethodGet,
		Path:        "/admin/ffmpeg",
		Summary:     "Which ffmpeg is installed, a download under way, and whether a newer build is out",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*ffmpegOutput, error) {
		return &ffmpegOutput{Body: s.ffmpeg()}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "updateFFmpeg",
		Method:      http.MethodPost,
		Path:        "/admin/ffmpeg/update",
		Summary:     "Download the newest build in the background and put it in place",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*ffmpegOutput, error) {
		if s.deps.FFmpeg == nil {
			return nil, toHTTP(errFFmpegNotManaged)
		}
		if err := s.deps.FFmpeg.Update(ctx); err != nil {
			return nil, toHTTP(err)
		}
		return &ffmpegOutput{Body: s.ffmpeg()}, nil
	})
}
