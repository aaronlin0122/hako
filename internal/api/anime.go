package api

import (
	"context"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/anime"
	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/share"
)

// WorkCard is a work on the shelf.
type WorkCard struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	AirDate      string `json:"airDate" doc:"YYYY-MM-DD, or empty"`
	Season       string `json:"season" doc:"Broadcast season by its first month, e.g. 2023-10; empty if unknown"`
	HasPoster    bool   `json:"hasPoster"`
	HasBackdrop  bool   `json:"hasBackdrop"`
	ImageVersion int64  `json:"imageVersion" doc:"Changes when the poster or backdrop does; image URLs carry it as v"`
	Available    int    `json:"available" doc:"Episodes with a file"`
	Total        int    `json:"total" doc:"Episodes Bangumi lists"`
	R18          bool   `json:"r18"`
}

func toWorkCard(c anime.WorkCard) WorkCard {
	return WorkCard{
		ID: c.ID, Title: c.Title, AirDate: c.AirDate, Season: c.Season, HasPoster: c.HasPoster, HasBackdrop: c.HasBackdrop,
		ImageVersion: c.ImagesAt, Available: c.Available, Total: c.Total, R18: c.R18,
	}
}

// EpisodeRef names an episode briefly.
type EpisodeRef struct {
	ID        int64   `json:"id"`
	Number    float64 `json:"number"`
	Title     string  `json:"title"`
	Thumbnail bool    `json:"thumbnail" doc:"A still is ready at /anime/episodes/{id}/thumbnail"`
}

func toEpisodeRef(e anime.EpisodeRef) EpisodeRef {
	return EpisodeRef{ID: e.ID, Number: e.Number, Title: e.Title, Thumbnail: e.Thumbnail}
}

// ContinueItem is a place to pick up from.
type ContinueItem struct {
	Work     WorkCard   `json:"work"`
	Episode  EpisodeRef `json:"episode"`
	Position float64    `json:"position" doc:"Seconds already watched; 0 to start the episode"`
	Duration float64    `json:"duration"`
}

// HistoryItem is an episode the user watched some of.
type HistoryItem struct {
	Work     WorkCard   `json:"work"`
	Episode  EpisodeRef `json:"episode"`
	Position float64    `json:"position" doc:"Seconds watched"`
	Duration float64    `json:"duration"`
	Finished bool       `json:"finished"`
	At       int64      `json:"at" doc:"When the user last watched it, in Unix milliseconds"`
}

type historyOutput struct {
	Body struct {
		Items []HistoryItem `json:"items" doc:"The latest first, at most 30"`
	}
}

// Shelf is one broadcast season.
type Shelf struct {
	Key   string      `json:"key"`
	Works []ShelfWork `json:"works"`
}

// ShelfWork is a work on a shelf with the user's way through it.
type ShelfWork struct {
	WorkCard
	Watched int  `json:"watched" doc:"Episodes with a file the user has finished"`
	Started bool `json:"started" doc:"The user has begun at least one of its episodes"`
}

// RecentWork is a work that got episodes lately.
type RecentWork struct {
	Work        WorkCard `json:"work"`
	NewEpisodes int      `json:"newEpisodes" doc:"Episodes added in the last 14 days"`
}

type homeOutput struct {
	Body struct {
		Continue []ContinueItem `json:"continue"`
		Recent   []RecentWork   `json:"recent" doc:"Works with episodes added lately, newest first; empty while the whole library is new"`
		Shelves  []Shelf        `json:"shelves"`
	}
}

// Episode is an episode with the user's progress.
type Episode struct {
	ID              int64   `json:"id"`
	Number          float64 `json:"number"`
	Title           string  `json:"title"`
	Summary         string  `json:"summary" doc:"What happens in it, in Chinese; often empty"`
	AirDate         string  `json:"airDate"`
	DurationSeconds int     `json:"durationSeconds"`
	Available       bool    `json:"available"`
	Format          string  `json:"format" doc:"File extension, e.g. mp4; empty without a file"`
	SizeBytes       int64   `json:"sizeBytes"`
	Width           int     `json:"width" doc:"Picture width once the file has been probed, else 0"`
	Height          int     `json:"height" doc:"Picture height once the file has been probed, else 0"`
	Thumbnail       bool    `json:"thumbnail"`
	Position        float64 `json:"position"`
	Duration        float64 `json:"duration"`
	Finished        bool    `json:"finished"`
}

// WorkDetail is the work page.
type WorkDetail struct {
	WorkCard
	OriginalTitle string      `json:"originalTitle"`
	Summary       string      `json:"summary"`
	Episodes      []Episode   `json:"episodes"`
	Next          *EpisodeRef `json:"next,omitempty" doc:"The episode the play button starts"`
	Resume        bool        `json:"resume" doc:"True when the user has watched some of the work"`
	CanDownload   bool        `json:"canDownload" doc:"The user may save the episodes, one by one or the whole work as a ZIP"`
}

type posterInput struct {
	ID   int64  `path:"id"`
	V    int64  `query:"v" doc:"The work's imageVersion, so a new image is not hidden by the cache"`
	Size string `query:"size" enum:"full,small" default:"full" doc:"small is scaled down for tiles and lists"`
}

type imageInput struct {
	ID int64 `path:"id"`
	V  int64 `query:"v" doc:"The work's imageVersion, so a new image is not hidden by the cache"`
}

// imageCache lets browsers keep an image as long as its URL, which changes
// with the image, stays the same.
const imageCache = "private, max-age=2592000, immutable"

type workOutput struct {
	Body WorkDetail
}

type idInput struct {
	ID int64 `path:"id"`
}

type progressInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Position float64 `json:"position" minimum:"0"`
		Duration float64 `json:"duration" minimum:"0"`
	}
}

type watchedInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Watched bool `json:"watched"`
		Earlier bool `json:"earlier,omitempty" doc:"Also the work's earlier episodes"`
	}
}

// Job is a background job's state.
// requireWatcher lets through users who may watch anime. A work marked
// R18, or one of its episodes, is not found for those who may not see it.
func (s *server) requireWatcher(ctx huma.Context, next func(huma.Context)) {
	s.requireUser(ctx, func(ctx huma.Context) {
		u := currentUser(ctx.Context())
		if u == nil || !u.Can(auth.KindAnime, auth.AccessView) {
			s.writeErr(ctx, errCannotWatch)
			return
		}
		if !u.SeesR18() {
			if err := s.hideR18(ctx); err != nil {
				s.writeErr(ctx, err)
				return
			}
		}
		next(ctx)
	})
}

// hideR18 refuses, as not found, a request for a work marked R18 or one of
// its episodes.
func (s *server) hideR18(ctx huma.Context) *apperr.Error {
	path := ctx.Operation().Path
	work := strings.HasPrefix(path, "/anime/works/{id}")
	if !work && !strings.HasPrefix(path, "/anime/episodes/{id}") {
		return nil
	}
	id, err := strconv.ParseInt(ctx.Param("id"), 10, 64)
	if err != nil {
		return nil // huma refuses it
	}
	var r18 bool
	if work {
		r18, err = s.deps.Anime.R18(ctx.Context(), id, 0)
	} else {
		r18, err = s.deps.Anime.R18(ctx.Context(), 0, id)
	}
	switch {
	case err != nil:
		slog.Error("check R18", "err", err)
		return apperr.ErrInternal
	case r18 && work:
		return anime.ErrWorkNotFound
	case r18:
		return anime.ErrEpisodeNotFound
	}
	return nil
}

// toWorkDetail is the work page; canDownload says whether its viewer may
// save the episodes.
func toWorkDetail(w *anime.WorkDetail, canDownload bool) WorkDetail {
	d := WorkDetail{
		WorkCard: toWorkCard(w.WorkCard), OriginalTitle: w.OriginalTitle, Summary: w.Summary,
		Episodes: make([]Episode, 0, len(w.Episodes)), Resume: w.Resume, CanDownload: canDownload,
	}
	for _, e := range w.Episodes {
		d.Episodes = append(d.Episodes, Episode{
			ID: e.ID, Number: e.Number, Title: e.Title, Summary: e.Summary, AirDate: e.AirDate, DurationSeconds: e.DurationSeconds,
			Available: e.Available, Format: e.Format, SizeBytes: e.SizeBytes,
			Width: e.Width, Height: e.Height, Thumbnail: e.Thumbnail,
			Position: e.Position, Duration: e.Duration, Finished: e.Finished,
		})
	}
	if w.Next != nil {
		n := toEpisodeRef(*w.Next)
		d.Next = &n
	}
	return d
}

// video sends an episode's file for the player. With ffmpeg the player
// streams HLS instead, and the file as it is goes only to those who may
// save it (mayDownload).
func (s *server) video(ctx context.Context, id int64, mayDownload bool) (*huma.StreamResponse, error) {
	if s.deps.Anime.HasTools() && !mayDownload {
		return nil, toHTTP(auth.ErrCannotDownload)
	}
	path, err := s.deps.Anime.EpisodeFile(ctx, id)
	if err != nil {
		return nil, toHTTP(err)
	}
	return serveFile(path, videoType(path), "private, no-cache"), nil
}

// downloadEpisode sends an episode's video file as it is; via is the share
// link it came through, or nil.
func (s *server) downloadEpisode(ctx context.Context, id int64, via *share.Link) (*huma.StreamResponse, error) {
	path, err := s.deps.Anime.EpisodeFile(ctx, id)
	if err != nil {
		return nil, toHTTP(err)
	}
	title, _, err := s.deps.Anime.EpisodeOf(ctx, id)
	if err != nil {
		return nil, toHTTP(err)
	}
	name := filepath.Base(path)
	inner := serveFile(path, "application/octet-stream", "private, no-cache")
	return &huma.StreamResponse{Body: func(hctx huma.Context) {
		// A resumed download asks for a later range: count only the start.
		if rng := hctx.Header("Range"); rng == "" || strings.HasPrefix(rng, "bytes=0-") {
			s.recordDownload(ctx, activity.Download, title+" / "+name, via)
		}
		hctx.SetHeader("Content-Disposition", attachment(name))
		inner.Body(hctx)
	}}, nil
}

// zipWork sends every episode of a work with its subtitle files as one ZIP;
// via is the share link it came through, or nil.
func (s *server) zipWork(ctx context.Context, id int64, via *share.Link) (*huma.StreamResponse, error) {
	title, files, err := s.deps.Anime.WorkFiles(ctx, id)
	if err != nil {
		return nil, toHTTP(err)
	}
	entries := make([]zipEntry, 0, len(files))
	for _, f := range files {
		entries = append(entries, zipEntry{f.Path, f.Name})
	}
	z, err := streamZip(title, entries)
	if err == nil {
		s.recordDownload(ctx, activity.Zip, title, via)
	}
	return z, err
}

func (s *server) registerAnime() {
	watcher := huma.Middlewares{s.requireWatcher}
	tags := []string{"anime"}

	huma.Register(s.api, huma.Operation{
		OperationID: "animeHome",
		Method:      http.MethodGet,
		Path:        "/anime/home",
		Summary:     "Continue watching, recently added works and the season shelves",
		Tags:        tags,
		Middlewares: watcher,
	}, func(ctx context.Context, _ *struct{}) (*homeOutput, error) {
		h, err := s.deps.Anime.Home(ctx, currentUser(ctx).ID, currentUser(ctx).SeesR18())
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &homeOutput{}
		out.Body.Continue = make([]ContinueItem, 0, len(h.Continue))
		for _, c := range h.Continue {
			out.Body.Continue = append(out.Body.Continue, ContinueItem{
				Work: toWorkCard(c.Work), Episode: toEpisodeRef(c.Episode), Position: c.Position, Duration: c.Duration,
			})
		}
		out.Body.Recent = make([]RecentWork, 0, len(h.Recent))
		for _, r := range h.Recent {
			out.Body.Recent = append(out.Body.Recent, RecentWork{Work: toWorkCard(r.Work), NewEpisodes: r.NewEpisodes})
		}
		out.Body.Shelves = make([]Shelf, 0, len(h.Shelves))
		for _, sh := range h.Shelves {
			works := make([]ShelfWork, 0, len(sh.Works))
			for _, w := range sh.Works {
				works = append(works, ShelfWork{WorkCard: toWorkCard(w.WorkCard), Watched: w.Watched, Started: w.Started})
			}
			out.Body.Shelves = append(out.Body.Shelves, Shelf{Key: sh.Key, Works: works})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "animeHistory",
		Method:      http.MethodGet,
		Path:        "/anime/history",
		Summary:     "The episodes the user watched lately",
		Tags:        tags,
		Middlewares: watcher,
	}, func(ctx context.Context, _ *struct{}) (*historyOutput, error) {
		items, err := s.deps.Anime.History(ctx, currentUser(ctx).ID, currentUser(ctx).SeesR18())
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &historyOutput{}
		out.Body.Items = make([]HistoryItem, 0, len(items))
		for _, h := range items {
			out.Body.Items = append(out.Body.Items, HistoryItem{
				Work: toWorkCard(h.Work), Episode: toEpisodeRef(h.Episode), Position: h.Position,
				Duration: h.Duration, Finished: h.Finished, At: h.At,
			})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "animeWork",
		Method:      http.MethodGet,
		Path:        "/anime/works/{id}",
		Summary:     "A work with its episodes and the user's progress",
		Tags:        tags,
		Middlewares: watcher,
	}, func(ctx context.Context, in *idInput) (*workOutput, error) {
		w, err := s.deps.Anime.Work(ctx, in.ID, currentUser(ctx).ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &workOutput{Body: toWorkDetail(w, currentUser(ctx).Can(auth.KindAnime, auth.AccessDownload))}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "animePoster",
		Method:      http.MethodGet,
		Path:        "/anime/works/{id}/poster",
		Summary:     "The work's poster image",
		Tags:        tags,
		Middlewares: watcher,
		Responses:   binaryResponse("image/jpeg"),
	}, func(ctx context.Context, in *posterInput) (*huma.StreamResponse, error) {
		get := s.deps.Anime.PosterFile
		if in.Size == "small" {
			get = s.deps.Anime.SmallPosterFile
		}
		path, err := get(ctx, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveFile(path, "image/jpeg", imageCache), nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "animeBackdrop",
		Method:      http.MethodGet,
		Path:        "/anime/works/{id}/backdrop",
		Summary:     "The work's backdrop image, from TMDB",
		Tags:        tags,
		Middlewares: watcher,
		Responses:   binaryResponse("image/jpeg"),
	}, func(ctx context.Context, in *imageInput) (*huma.StreamResponse, error) {
		path, err := s.deps.Anime.BackdropFile(ctx, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveFile(path, "image/jpeg", imageCache), nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "animeVideo",
		Method:      http.MethodGet,
		Path:        "/anime/episodes/{id}/video",
		Summary:     "The episode's video file, with Range support: to play when the server has no ffmpeg, else only for those who may download anime",
		Tags:        tags,
		Middlewares: watcher,
		Responses:   binaryResponse("video/mp4"),
	}, func(ctx context.Context, in *idInput) (*huma.StreamResponse, error) {
		return s.video(ctx, in.ID, currentUser(ctx).Can(auth.KindAnime, auth.AccessDownload))
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "downloadEpisode",
		Method:      http.MethodGet,
		Path:        "/anime/episodes/{id}/download",
		Summary:     "Save the episode's video file as it is, for those who may download anime",
		Tags:        tags,
		Middlewares: watcher,
		Responses:   binaryResponse("application/octet-stream"),
	}, func(ctx context.Context, in *idInput) (*huma.StreamResponse, error) {
		if !currentUser(ctx).Can(auth.KindAnime, auth.AccessDownload) {
			return nil, toHTTP(auth.ErrCannotDownload)
		}
		return s.downloadEpisode(ctx, in.ID, nil)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "zipWork",
		Method:      http.MethodGet,
		Path:        "/anime/works/{id}/zip",
		Summary:     "Save every episode of the work with its subtitle files as one ZIP, for those who may download anime",
		Tags:        tags,
		Middlewares: watcher,
		Responses:   binaryResponse("application/zip"),
	}, func(ctx context.Context, in *idInput) (*huma.StreamResponse, error) {
		if !currentUser(ctx).Can(auth.KindAnime, auth.AccessDownload) {
			return nil, toHTTP(auth.ErrCannotDownload)
		}
		return s.zipWork(ctx, in.ID, nil)
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "saveProgress",
		Method:        http.MethodPut,
		Path:          "/anime/episodes/{id}/progress",
		Summary:       "Record how far the user got",
		Tags:          tags,
		Middlewares:   watcher,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *progressInput) (*struct{}, error) {
		s.touch(ctx, "watch")
		u := currentUser(ctx)
		if err := s.deps.Anime.SaveProgress(ctx, u.ID, in.ID, in.Body.Position, in.Body.Duration); err != nil {
			return nil, toHTTP(err)
		}
		// Logged from progress, not from opening the player: the next
		// episode's playback is asked for ahead of time, before anyone
		// watches it.
		if title, number, err := s.deps.Anime.EpisodeOf(ctx, in.ID); err == nil && s.watches.first(u.ID, in.ID, time.Now()) {
			s.recordAs(ctx, u.ID, u.DisplayName, activity.Watch, title, activity.Detail{Episode: number})
		}
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "hideFromContinue",
		Method:        http.MethodPost,
		Path:          "/anime/works/{id}/hide-from-continue",
		Summary:       "Take a work out of continue watching until it is watched again",
		Tags:          tags,
		Middlewares:   watcher,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *workIDInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Anime.HideFromContinue(ctx, currentUser(ctx).ID, in.ID))
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "markWatched",
		Method:        http.MethodPut,
		Path:          "/anime/episodes/{id}/watched",
		Summary:       "Mark an episode, and with earlier the ones before it, watched or not",
		Tags:          tags,
		Middlewares:   watcher,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *watchedInput) (*struct{}, error) {
		err := s.deps.Anime.MarkWatched(ctx, currentUser(ctx).ID, in.ID, in.Body.Watched, in.Body.Earlier)
		return nil, toHTTP(err)
	})
}
