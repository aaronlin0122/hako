package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/aaronlin0122/hako/internal/activity"
)

// watchAgain is how long after a recorded watch the same person opening
// the same episode counts as watching it again.
const watchAgain = 30 * time.Minute

// watchLog keeps the last recorded watch per person and episode.
type watchLog struct {
	mu   sync.Mutex
	last map[[2]int64]time.Time
}

// first reports whether a watch of episode by user at now should be
// recorded, and if so notes it.
func (l *watchLog) first(user, episode int64, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last == nil {
		l.last = map[[2]int64]time.Time{}
	}
	key := [2]int64{user, episode}
	if at, ok := l.last[key]; ok && now.Sub(at) < watchAgain {
		return false
	}
	for k, at := range l.last {
		if now.Sub(at) >= watchAgain {
			delete(l.last, k)
		}
	}
	l.last[key] = now
	return true
}

// Playback tells the player how to play an episode.
type Playback struct {
	Mode         string          `json:"mode" enum:"hls,direct" doc:"hls: stream from hls/master.m3u8; direct: play the file itself"`
	Duration     float64         `json:"duration"`
	Audio        []AudioTrack    `json:"audio"`
	DefaultAudio int             `json:"defaultAudio" doc:"Stream index played first; -1 when there is no audio"`
	Subtitles    []SubtitleTrack `json:"subtitles"`
	Fonts        []string        `json:"fonts" doc:"Fonts attached to the video, under /api/anime/fonts/"`
	Storyboard   bool            `json:"storyboard" doc:"Scrubbing previews are ready at storyboard/storyboard.vtt"`
	Opening      *Span           `json:"opening,omitempty" doc:"The opening song, from the file's chapter marks or found by ear"`
	Ending       *Span           `json:"ending,omitempty" doc:"The ending song, from the file's chapter marks or found by ear"`
}

// Span is a stretch of an episode, in seconds on the player's clock.
type Span struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Auto  bool    `json:"auto" doc:"The player may skip it without asking; false for a song found by ear that may be part of the story"`
}

// AudioTrack is an audio stream.
type AudioTrack struct {
	Index    int    `json:"index"`
	Number   int    `json:"number" doc:"Place among the audio tracks, from 1"`
	Title    string `json:"title"`
	Language string `json:"language" doc:"BCP 47 base language, e.g. ja; empty when unknown"`
}

// SubtitleTrack is a subtitle the player renders with libass.
type SubtitleTrack struct {
	ID        string `json:"id" doc:"f<n> for the n-th subtitle file, s<n> for stream n in the video; a t after it for that track in Traditional characters"`
	Number    int    `json:"number" doc:"Place among the subtitle files, or among the embedded subtitles, from 1"`
	Title     string `json:"title"`
	Language  string `json:"language" doc:"BCP 47 base language, e.g. zh; empty when unknown"`
	Script    string `json:"script" enum:"traditional,simplified," doc:"For Chinese, when the name or title says"`
	Converted bool   `json:"converted" doc:"A Simplified track turned into Traditional characters"`
	Default   bool   `json:"default"`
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

type fontInput struct {
	Name string `path:"name" maxLength:"80"`
}

// playback tells the player how to play episode id.
func (s *server) playback(ctx context.Context, id int64) (*playbackOutput, error) {
	p, err := s.deps.Anime.Playback(ctx, id)
	if err != nil {
		return nil, toHTTP(err)
	}
	out := Playback{Mode: "direct", Duration: p.Duration, DefaultAudio: p.DefaultAudio, Storyboard: p.Storyboard,
		Audio: make([]AudioTrack, 0, len(p.Audio)), Subtitles: make([]SubtitleTrack, 0, len(p.Subtitles)),
		Fonts: p.Fonts}
	if p.HLS {
		out.Mode = "hls"
	}
	if p.Opening != nil {
		out.Opening = &Span{Start: p.Opening.Start, End: p.Opening.End, Auto: p.Opening.Auto}
	}
	if p.Ending != nil {
		out.Ending = &Span{Start: p.Ending.Start, End: p.Ending.End, Auto: p.Ending.Auto}
	}
	if out.Fonts == nil {
		out.Fonts = []string{}
	}
	for _, a := range p.Audio {
		out.Audio = append(out.Audio, AudioTrack{Index: a.Index, Number: a.Number, Title: a.Title, Language: a.Language})
	}
	for _, t := range p.Subtitles {
		out.Subtitles = append(out.Subtitles, SubtitleTrack{ID: t.ID, Number: t.Number, Title: t.Title,
			Language: t.Language, Script: t.Script, Converted: t.Converted, Default: t.Default})
	}
	return &playbackOutput{Body: out}, nil
}

const playlistType = "application/vnd.apple.mpegurl"

func (s *server) hlsMaster(ctx context.Context, id int64, audio int) (*huma.StreamResponse, error) {
	pl, err := s.deps.Anime.HLSMaster(ctx, id, audio)
	if err != nil {
		return nil, toHTTP(err)
	}
	return serveText(pl, playlistType), nil
}

func (s *server) hlsPlaylist(ctx context.Context, id int64, variant string, audio int) (*huma.StreamResponse, error) {
	pl, err := s.deps.Anime.HLSPlaylist(ctx, id, variant, audio)
	if err != nil {
		return nil, toHTTP(err)
	}
	return serveText(pl, playlistType), nil
}

func (s *server) hlsSegment(ctx context.Context, id int64, variant, segment string, audio int) (*huma.StreamResponse, error) {
	n, _ := strconv.Atoi(strings.TrimSuffix(segment, ".ts"))
	path, err := s.deps.Anime.HLSSegment(ctx, id, variant, audio, n)
	if err != nil {
		return nil, toHTTP(err)
	}
	return serveFile(path, "video/mp2t", "private, max-age=600"), nil
}

func (s *server) subtitle(ctx context.Context, id int64, name string) (*huma.StreamResponse, error) {
	path, err := s.deps.Anime.SubtitleFile(ctx, id, name)
	if err != nil {
		return nil, toHTTP(err)
	}
	return serveGzipped(path, "text/x-ssa; charset=utf-8", "private, no-cache"), nil
}

func (s *server) font(name string) (*huma.StreamResponse, error) {
	path, err := s.deps.Anime.FontFile(name)
	if err != nil {
		return nil, toHTTP(err)
	}
	// The name is the content's hash: it never changes.
	const cache = "private, max-age=31536000, immutable"
	// WOFF fonts are compressed already.
	if strings.HasSuffix(name, ".woff") || strings.HasSuffix(name, ".woff2") {
		return serveFile(path, "application/octet-stream", cache), nil
	}
	return serveGzipped(path, "application/octet-stream", cache), nil
}

func (s *server) thumbnail(ctx context.Context, id int64) (*huma.StreamResponse, error) {
	path, err := s.deps.Anime.ThumbnailFile(ctx, id)
	if err != nil {
		return nil, toHTTP(err)
	}
	return serveFile(path, "image/jpeg", "private, no-cache"), nil
}

func (s *server) storyboard(ctx context.Context, id int64, name string) (*huma.StreamResponse, error) {
	path, err := s.deps.Anime.StoryboardFile(ctx, id, name)
	if err != nil {
		return nil, toHTTP(err)
	}
	if strings.HasSuffix(name, ".vtt") {
		return serveGzipped(path, "text/vtt; charset=utf-8", "private, no-cache"), nil
	}
	return serveFile(path, "image/jpeg", "private, no-cache"), nil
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
		out, err := s.playback(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		u := currentUser(ctx)
		// The sitting is marked only once the watch can be logged, so a
		// failed lookup is tried again on the next open.
		if title, number, err := s.deps.Anime.EpisodeOf(ctx, in.ID); err == nil && s.watches.first(u.ID, in.ID, time.Now()) {
			s.recordAs(ctx, u.ID, u.DisplayName, activity.Watch, title, activity.Detail{Episode: number})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "animeHLSMaster",
		Method:      http.MethodGet,
		Path:        "/anime/episodes/{id}/hls/master.m3u8",
		Summary:     "HLS master playlist: the original video when it can be remuxed, and smaller encodes",
		Tags:        tags,
		Middlewares: watcher,
		Responses:   binaryResponse(playlistType),
	}, func(ctx context.Context, in *hlsInput) (*huma.StreamResponse, error) {
		return s.hlsMaster(ctx, in.ID, in.Audio)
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
		return s.hlsPlaylist(ctx, in.ID, in.Variant, in.Audio)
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
		return s.hlsSegment(ctx, in.ID, in.Variant, in.Segment, in.Audio)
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
		return s.subtitle(ctx, in.ID, in.Name)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "animeFont",
		Method:      http.MethodGet,
		Path:        "/anime/fonts/{name}",
		Summary:     "A font attached to a video, named by its content",
		Tags:        tags,
		Middlewares: watcher,
		Responses:   binaryResponse("font/ttf"),
	}, func(_ context.Context, in *fontInput) (*huma.StreamResponse, error) {
		return s.font(in.Name)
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
		return s.thumbnail(ctx, in.ID)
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
		return s.storyboard(ctx, in.ID, in.Name)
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
