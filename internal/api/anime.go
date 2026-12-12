package api

import (
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/aaronlin0122/hako/internal/anime"
	"github.com/aaronlin0122/hako/internal/httpgzip"
	"github.com/aaronlin0122/hako/internal/place"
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
}

func toWorkCard(c anime.WorkCard) WorkCard {
	return WorkCard{
		ID: c.ID, Title: c.Title, AirDate: c.AirDate, Season: c.Season, HasPoster: c.HasPoster, HasBackdrop: c.HasBackdrop,
		ImageVersion: c.ImagesAt, Available: c.Available, Total: c.Total,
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

// BangumiSubject is a search hit.
type BangumiSubject struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	OriginalTitle string `json:"originalTitle"`
	AirDate       string `json:"airDate"`
	Platform      string `json:"platform"`
	Episodes      int    `json:"episodes"`
	ImageURL      string `json:"imageUrl"`
}

type searchInput struct {
	Q string `query:"q" minLength:"1" maxLength:"100"`
}

type searchOutput struct {
	Body []BangumiSubject
}

type previewInput struct {
	Body struct {
		Source    string `json:"source" doc:"A folder or video on this computer"`
		SubjectID int64  `json:"subjectId"`
		Title     string `json:"title,omitempty" maxLength:"200" doc:"Replaces the Bangumi title"`
	}
}

// PreviewFile is one video found at the source.
type PreviewFile struct {
	Source    string   `json:"source"`
	Size      int64    `json:"size"`
	Number    float64  `json:"number" doc:"Recognised episode, 0 if none"`
	Skip      bool     `json:"skip"`
	Reason    string   `json:"reason" enum:"extra,unknown_number,duplicate,already_have," doc:"Why it is skipped"`
	Subtitles []string `json:"subtitles" doc:"Subtitle files that go with it, Traditional Chinese first"`
	Target    string   `json:"target" doc:"Path it would get under <library>/anime"`
}

type previewOutput struct {
	Body struct {
		Title         string        `json:"title"`
		OriginalTitle string        `json:"originalTitle"`
		AirDate       string        `json:"airDate"`
		Episodes      int           `json:"episodes"`
		WorkID        int64         `json:"workId" doc:"Set when the work is already in the library"`
		Folder        string        `json:"folder"`
		Files         []PreviewFile `json:"files"`
		TotalBytes    int64         `json:"totalBytes"`
		SameVolume    bool          `json:"sameVolume"`
		InLibrary     bool          `json:"inLibrary" doc:"The source is already in the library: it can only be moved"`
		FreeBytes     uint64        `json:"freeBytes"`
		LastMode      string        `json:"lastMode" enum:"link,copy,move"`
		Metadata      string        `json:"metadata" enum:"tmdb,bangumi,bangumi_no_key" doc:"Where the title and summary come from: TMDB's Traditional Chinese, or Bangumi's text as it is because TMDB has none or no key is set"`
	}
}

// ImportItem is one file to add.
type ImportItem struct {
	Source    string   `json:"source"`
	Number    float64  `json:"number"`
	Subtitles []string `json:"subtitles,omitempty" maxItems:"20"`
}

type importInput struct {
	Body struct {
		SubjectID int64        `json:"subjectId"`
		Title     string       `json:"title" maxLength:"200"`
		Source    string       `json:"source"`
		Mode      string       `json:"mode" enum:"link,copy,move"`
		Items     []ImportItem `json:"items" maxItems:"2000"`
	}
}

type importOutput struct {
	Body struct {
		WorkID int64 `json:"workId"`
		JobID  int64 `json:"jobId"`
	}
}

// Job is a background job's state.
// requireWatcher lets through users who may watch anime.
func (s *server) requireWatcher(ctx huma.Context, next func(huma.Context)) {
	s.requireUser(ctx, func(ctx huma.Context) {
		if u := currentUser(ctx.Context()); u == nil || !(u.IsAdmin() || u.CanWatchAnime) {
			s.writeErr(ctx, errCannotWatch)
			return
		}
		next(ctx)
	})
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
		h, err := s.deps.Anime.Home(ctx, currentUser(ctx).ID)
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
		items, err := s.deps.Anime.History(ctx, currentUser(ctx).ID)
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
		d := WorkDetail{
			WorkCard: toWorkCard(w.WorkCard), OriginalTitle: w.OriginalTitle, Summary: w.Summary,
			Episodes: make([]Episode, 0, len(w.Episodes)), Resume: w.Resume,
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
		return &workOutput{Body: d}, nil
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
		Summary:     "The episode's video file, with Range support",
		Tags:        tags,
		Middlewares: watcher,
		Responses:   binaryResponse("video/mp4"),
	}, func(ctx context.Context, in *idInput) (*huma.StreamResponse, error) {
		path, err := s.deps.Anime.EpisodeFile(ctx, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveFile(path, videoType(path), "private, no-cache"), nil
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
		err := s.deps.Anime.SaveProgress(ctx, currentUser(ctx).ID, in.ID, in.Body.Position, in.Body.Duration)
		return nil, toHTTP(err)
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

func (s *server) registerAnimeAdmin() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "searchBangumi",
		Method:      http.MethodGet,
		Path:        "/admin/anime/search",
		Summary:     "Search Bangumi for a work",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *searchInput) (*searchOutput, error) {
		subjects, err := s.deps.Anime.Search(ctx, strings.TrimSpace(in.Q))
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &searchOutput{Body: make([]BangumiSubject, 0, len(subjects))}
		for i := range subjects {
			sub := &subjects[i]
			out.Body = append(out.Body, BangumiSubject{
				ID: sub.ID, Title: sub.Title(), OriginalTitle: sub.Name, AirDate: sub.Date,
				Platform: sub.Platform, Episodes: sub.Episodes(), ImageURL: sub.Images.Common,
			})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "previewImport",
		Method:      http.MethodPost,
		Path:        "/admin/anime/preview",
		Summary:     "What importing a folder would do",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *previewInput) (*previewOutput, error) {
		p, err := s.deps.Anime.Preview(ctx, in.Body.Source, in.Body.SubjectID, in.Body.Title)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &previewOutput{}
		b := &out.Body
		b.Title, b.OriginalTitle, b.AirDate, b.Episodes = p.Title, p.OriginalTitle, p.AirDate, p.Episodes
		b.WorkID, b.Folder, b.TotalBytes = p.WorkID, p.Folder, p.TotalBytes
		b.SameVolume, b.InLibrary, b.FreeBytes, b.LastMode = p.SameVolume, p.InLibrary, p.FreeBytes, string(p.LastMode)
		b.Metadata = p.Metadata
		b.Files = make([]PreviewFile, 0, len(p.Files))
		for _, f := range p.Files {
			if f.Subtitles == nil {
				f.Subtitles = []string{}
			}
			b.Files = append(b.Files, PreviewFile{
				Source: f.Source, Size: f.Size, Number: f.Number, Skip: f.Skip, Reason: f.Reason,
				Subtitles: f.Subtitles, Target: f.Target,
			})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "startImport",
		Method:        http.MethodPost,
		Path:          "/admin/anime/import",
		Summary:       "Add the work now and queue its files",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, in *importInput) (*importOutput, error) {
		items := make([]anime.ImportItem, 0, len(in.Body.Items))
		for _, it := range in.Body.Items {
			items = append(items, anime.ImportItem{Source: it.Source, Number: it.Number, Subtitles: it.Subtitles})
		}
		workID, jobID, err := s.deps.Anime.StartImport(ctx, anime.ImportRequest{
			SubjectID: in.Body.SubjectID, Title: in.Body.Title, Source: in.Body.Source,
			Mode: place.Mode(in.Body.Mode), Items: items,
		})
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &importOutput{}
		out.Body.WorkID, out.Body.JobID = workID, jobID
		return out, nil
	})
}

func binaryResponse(contentType string) map[string]*huma.Response {
	return map[string]*huma.Response{
		"200": {Description: "The file", Content: map[string]*huma.MediaType{contentType: {}}},
	}
}

func videoType(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mkv":
		return "video/x-matroska"
	}
	return "application/octet-stream"
}

// serveFile streams a file with Range and If-Modified-Since support.
func serveFile(path, contentType, cacheControl string) *huma.StreamResponse {
	return &huma.StreamResponse{Body: func(ctx huma.Context) {
		r, w := humago.Unwrap(ctx)
		f, err := os.Open(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", cacheControl)
		http.ServeContent(w, r, filepath.Base(path), fi.ModTime(), f)
	}}
}

// serveGzipped is serveFile for subtitles and fonts, which shrink by half
// or more and can run to megabytes: a browser that takes gzip gets the file
// gzipped as it is read. Gzipped answers are whole files; a range request
// gets the plain file.
func serveGzipped(path, contentType, cacheControl string) *huma.StreamResponse {
	plain := serveFile(path, contentType, cacheControl)
	return &huma.StreamResponse{Body: func(ctx huma.Context) {
		r, w := humago.Unwrap(ctx)
		w.Header().Add("Vary", "Accept-Encoding")
		if r.Header.Get("Range") != "" || !httpgzip.Accepts(r.Header.Get("Accept-Encoding")) {
			plain.Body(ctx)
			return
		}
		f, err := os.Open(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		modified := fi.ModTime().UTC().Truncate(time.Second)
		if since, err := http.ParseTime(r.Header.Get("If-Modified-Since")); err == nil && !modified.After(since) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", cacheControl)
		w.Header().Set("Last-Modified", modified.Format(http.TimeFormat))
		w.Header().Set("Content-Encoding", "gzip")
		if r.Method == http.MethodHead {
			return
		}
		zw := gzip.NewWriter(w)
		if _, err := io.Copy(zw, f); err != nil {
			return
		}
		zw.Close()
	}}
}
