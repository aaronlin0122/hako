package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/anime"
	"github.com/aaronlin0122/hako/internal/media"
)

// Playback tells the player how to play an episode.
type Playback struct {
	Mode         string          `json:"mode" enum:"hls,direct" doc:"hls: stream from hls/master.m3u8; direct: play the file itself"`
	Duration     float64         `json:"duration"`
	Audio        []AudioTrack    `json:"audio"`
	DefaultAudio int             `json:"defaultAudio" doc:"Stream index played first; -1 when there is no audio"`
	Subtitles    []SubtitleTrack `json:"subtitles"`
	Fonts        []string        `json:"fonts" doc:"Fonts attached to the video, under fonts/"`
	Storyboard   bool            `json:"storyboard" doc:"Scrubbing previews are ready at storyboard/storyboard.vtt"`
}

// AudioTrack is an audio stream.
type AudioTrack struct {
	Index int    `json:"index"`
	Label string `json:"label"`
}

// SubtitleTrack is a subtitle the player renders with libass.
type SubtitleTrack struct {
	ID      string `json:"id" doc:"file, or s<stream index>"`
	Label   string `json:"label"`
	Default bool   `json:"default"`
}

type playbackOutput struct {
	Body Playback
}

type hlsInput struct {
	ID    int64 `path:"id"`
	Audio int   `query:"audio" default:"-1" minimum:"-1" doc:"Audio stream index; -1 for the default"`
}

type hlsVariantInput struct {
	ID      int64  `path:"id"`
	Variant string `path:"variant" pattern:"^(src|[0-9]{3,4})$"`
	Audio   int    `query:"audio" default:"-1" minimum:"-1"`
}

type hlsSegmentInput struct {
	ID      int64  `path:"id"`
	Variant string `path:"variant" pattern:"^(src|[0-9]{3,4})$"`
	Segment string `path:"segment" pattern:"^[0-9]{1,5}\\.ts$" doc:"<n>.ts"`
	Audio   int    `query:"audio" default:"-1" minimum:"-1"`
}

type episodeFileInput struct {
	ID   int64  `path:"id"`
	Name string `path:"name" maxLength:"255"`
}

func (s *server) registerPlayback() {
	watcher := huma.Middlewares{s.requireWatcher}
	tags := []string{"anime"}

	huma.Register(s.api, huma.Operation{
		OperationID: "animePlayback",
		Method:      http.MethodGet,
		Path:        "/anime/episodes/{id}/playback",
		Summary:     "How to play an episode: stream mode, audio tracks, subtitles and fonts",
		Tags:        tags,
		Middlewares: watcher,
	}, func(ctx context.Context, in *idInput) (*playbackOutput, error) {
		p, err := s.deps.Anime.Playback(ctx, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		if label, err := s.deps.Anime.EpisodeLabel(ctx, in.ID); err == nil {
			s.record(ctx, activity.Watch, label)
		}
		out := Playback{Mode: "direct", Duration: p.Duration, DefaultAudio: p.DefaultAudio, Storyboard: p.Storyboard,
			Audio: make([]AudioTrack, 0, len(p.Audio)), Subtitles: make([]SubtitleTrack, 0, len(p.Subtitles)),
			Fonts: p.Fonts}
		if p.HLS {
			out.Mode = "hls"
		}
		if out.Fonts == nil {
			out.Fonts = []string{}
		}
		for _, a := range p.Audio {
			out.Audio = append(out.Audio, AudioTrack{Index: a.Index, Label: a.Label})
		}
		for _, t := range p.Subtitles {
			out.Subtitles = append(out.Subtitles, SubtitleTrack{ID: t.ID, Label: t.Label, Default: t.Default})
		}
		return &playbackOutput{Body: out}, nil
	})

	const playlistType = "application/vnd.apple.mpegurl"
	huma.Register(s.api, huma.Operation{
		OperationID: "animeHLSMaster",
		Method:      http.MethodGet,
		Path:        "/anime/episodes/{id}/hls/master.m3u8",
		Summary:     "HLS master playlist: the original video when it can be remuxed, and smaller encodes",
		Tags:        tags,
		Middlewares: watcher,
		Responses:   binaryResponse(playlistType),
	}, func(ctx context.Context, in *hlsInput) (*huma.StreamResponse, error) {
		pl, err := s.deps.Anime.HLSMaster(ctx, in.ID, in.Audio)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveText(pl, playlistType), nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "animeHLSPlaylist",
		Method:      http.MethodGet,
		Path:        "/anime/episodes/{id}/hls/{variant}/index.m3u8",
		Summary:     "One rendition's segments",
		Tags:        tags,
		Middlewares: watcher,
		Responses:   binaryResponse(playlistType),
	}, func(ctx context.Context, in *hlsVariantInput) (*huma.StreamResponse, error) {
		pl, err := s.deps.Anime.HLSPlaylist(ctx, in.ID, in.Variant, in.Audio)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveText(pl, playlistType), nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "animeHLSSegment",
		Method:      http.MethodGet,
		Path:        "/anime/episodes/{id}/hls/{variant}/{segment}",
		Summary:     "One MPEG-TS segment, made by ffmpeg on demand",
		Tags:        tags,
		Middlewares: watcher,
		Responses:   binaryResponse("video/mp2t"),
	}, func(ctx context.Context, in *hlsSegmentInput) (*huma.StreamResponse, error) {
		n, _ := strconv.Atoi(strings.TrimSuffix(in.Segment, ".ts"))
		path, err := s.deps.Anime.HLSSegment(ctx, in.ID, in.Variant, in.Audio, n)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveFile(path, "video/mp2t", "private, max-age=600"), nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "animeSubtitle",
		Method:      http.MethodGet,
		Path:        "/anime/episodes/{id}/subtitles/{name}",
		Summary:     "A subtitle as UTF-8 ASS",
		Tags:        tags,
		Middlewares: watcher,
		Responses:   binaryResponse("text/x-ssa"),
	}, func(ctx context.Context, in *episodeFileInput) (*huma.StreamResponse, error) {
		path, err := s.deps.Anime.SubtitleFile(ctx, in.ID, in.Name)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveFile(path, "text/x-ssa; charset=utf-8", "private, no-cache"), nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "animeFont",
		Method:      http.MethodGet,
		Path:        "/anime/episodes/{id}/fonts/{name}",
		Summary:     "A font attached to the video",
		Tags:        tags,
		Middlewares: watcher,
		Responses:   binaryResponse("font/ttf"),
	}, func(ctx context.Context, in *episodeFileInput) (*huma.StreamResponse, error) {
		path, err := s.deps.Anime.FontFile(ctx, in.ID, in.Name)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveFile(path, "application/octet-stream", "private, max-age=86400"), nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "animeThumbnail",
		Method:      http.MethodGet,
		Path:        "/anime/episodes/{id}/thumbnail",
		Summary:     "A still from the episode",
		Tags:        tags,
		Middlewares: watcher,
		Responses:   binaryResponse("image/jpeg"),
	}, func(ctx context.Context, in *idInput) (*huma.StreamResponse, error) {
		path, err := s.deps.Anime.ThumbnailFile(ctx, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveFile(path, "image/jpeg", "private, no-cache"), nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "animeStoryboard",
		Method:      http.MethodGet,
		Path:        "/anime/episodes/{id}/storyboard/{name}",
		Summary:     "Scrubbing previews: storyboard.vtt and its image sheets",
		Tags:        tags,
		Middlewares: watcher,
		Responses:   binaryResponse("image/jpeg"),
	}, func(ctx context.Context, in *episodeFileInput) (*huma.StreamResponse, error) {
		path, err := s.deps.Anime.StoryboardFile(ctx, in.ID, in.Name)
		if err != nil {
			return nil, toHTTP(err)
		}
		ct := "image/jpeg"
		if strings.HasSuffix(in.Name, ".vtt") {
			ct = "text/vtt; charset=utf-8"
		}
		return serveFile(path, ct, "private, no-cache"), nil
	})
}

func serveText(body, contentType string) *huma.StreamResponse {
	return &huma.StreamResponse{Body: func(ctx huma.Context) {
		_, w := humago.Unwrap(ctx)
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Write([]byte(body))
	}}
}

// playbackHTTPError maps playback errors.
func playbackHTTPError(err error) (error, bool) {
	switch {
	case errorsIs(err, anime.ErrNoSuchTrack, anime.ErrNoSuchVariant, anime.ErrNotReady, media.ErrSegmentRange):
		return huma.Error404NotFound(err.Error()), true
	case errorsIs(err, media.ErrNoFFmpeg):
		return huma.Error503ServiceUnavailable(err.Error()), true
	}
	return nil, false
}
