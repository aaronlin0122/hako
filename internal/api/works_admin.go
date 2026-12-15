package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/anime"
)

// AdminWork is one work in the admin's list.
type AdminWork struct {
	ID            int64      `json:"id"`
	Title         string     `json:"title"`
	OriginalTitle string     `json:"originalTitle"`
	AirDate       string     `json:"airDate" doc:"YYYY-MM-DD, or empty"`
	Folder        string     `json:"folder" doc:"Its folder under the library's anime folder"`
	CustomTitle   bool       `json:"customTitle" doc:"The admin typed the title"`
	R18           bool       `json:"r18" doc:"Hidden from those who may not see R18"`
	Episodes      int        `json:"episodes" doc:"Episodes with a file"`
	Missing       int        `json:"missing" doc:"Episodes whose file is gone"`
	Unreadable    int        `json:"unreadable" doc:"Episodes whose file could not be read"`
	Total         int        `json:"total" doc:"Episodes Bangumi lists"`
	SizeBytes     int64      `json:"sizeBytes"`
	HasPoster     bool       `json:"hasPoster"`
	ImageVersion  int64      `json:"imageVersion"`
	CreatedAt     time.Time  `json:"createdAt"`
	LastWatchedAt *time.Time `json:"lastWatchedAt,omitempty"`
}

type adminWorksOutput struct {
	Body []AdminWork
}

type matchingWorksInput struct {
	Q string `query:"q" minLength:"1" maxLength:"200" required:"true" doc:"Part of a title, original title or folder name"`
}

type matchingWorksOutput struct {
	Body struct {
		IDs []int64 `json:"ids" doc:"The works that match, in no order"`
	}
}

type renameWorkInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Title string `json:"title" maxLength:"200" doc:"Empty goes back to the title from TMDB or Bangumi"`
	}
}

type workR18Input struct {
	ID   int64 `path:"id"`
	Body struct {
		R18 bool `json:"r18"`
	}
}

type forgetMissingOutput struct {
	Body struct {
		Episodes int `json:"episodes" doc:"How many episodes lost their file"`
	}
}

// Watching is one person watching an episode now.
type Watching struct {
	UserID   int64   `json:"userId"`
	User     string  `json:"user"`
	WorkID   int64   `json:"workId"`
	Title    string  `json:"title"`
	Number   float64 `json:"number"`
	Position float64 `json:"position"`
	Duration float64 `json:"duration"`
}

type watchingOutput struct {
	Body struct {
		Items []Watching `json:"items"`
	}
}

type workIDInput struct {
	ID int64 `path:"id"`
}

// EpisodeSongs are an episode's opening and ending as the player offers them.
type EpisodeSongs struct {
	ID      int64     `json:"id" doc:"The episode's id"`
	Number  float64   `json:"number"`
	Opening SongFound `json:"opening"`
	Ending  SongFound `json:"ending"`
}

// SongFound is an opening or an ending and where it comes from.
type SongFound struct {
	From string `json:"from" enum:"chapter,ear,none,waiting,later,unreadable,missing,no_ffmpeg" doc:"chapter: a chapter mark named for it; ear: found by comparing the work's episodes; none: neither; waiting: an analysis under way or queued will analyse it; later: the next analysis will; unreadable: its file could not be analysed; missing: its file is gone; no_ffmpeg: analysing it needs ffmpeg"`
	Span *Span  `json:"span,omitempty"`
}

type workSongsOutput struct {
	Body []EpisodeSongs
}

func toSongFound(span *anime.Span, from anime.SongSource) SongFound {
	out := SongFound{From: string(from)}
	if span != nil {
		out.Span = &Span{Start: span.Start, End: span.End, Auto: span.Auto}
	}
	return out
}

// AdminEpisodeFile is an episode that has a file.
type AdminEpisodeFile struct {
	ID        int64   `json:"id" doc:"The episode's id"`
	Number    float64 `json:"number"`
	Path      string  `json:"path" doc:"Inside the anime folder, '/'-separated"`
	SizeBytes int64   `json:"sizeBytes"`
}

type episodeFilesOutput struct {
	Body []AdminEpisodeFile
}

type removeWorkInput struct {
	ID          int64 `path:"id"`
	DeleteFiles bool  `query:"deleteFiles" doc:"Also delete the work's folder; otherwise it waits to be sorted again"`
}

func (s *server) registerWorksAdmin() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "watchingNow",
		Method:      http.MethodGet,
		Path:        "/admin/watching",
		Summary:     "Who is watching what right now",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*watchingOutput, error) {
		list, err := s.deps.Anime.WatchingNow(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &watchingOutput{}
		out.Body.Items = make([]Watching, 0, len(list))
		for _, w := range list {
			out.Body.Items = append(out.Body.Items, Watching{UserID: w.UserID, User: w.UserName, WorkID: w.WorkID, Title: w.WorkTitle,
				Number: w.Number, Position: w.Position, Duration: w.Duration})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "listAdminWorks",
		Method:      http.MethodGet,
		Path:        "/admin/anime/works",
		Summary:     "Every work, with how its files stand",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*adminWorksOutput, error) {
		works, err := s.deps.Anime.Works(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &adminWorksOutput{Body: make([]AdminWork, 0, len(works))}
		for _, w := range works {
			out.Body = append(out.Body, AdminWork{
				ID: w.ID, Title: w.Title, OriginalTitle: w.OriginalTitle, AirDate: w.AirDate, Folder: w.Folder,
				CustomTitle: w.CustomTitle, R18: w.R18, Episodes: w.Episodes, Missing: w.Missing, Unreadable: w.Unreadable,
				Total: w.TotalEpisodes, SizeBytes: w.SizeBytes, HasPoster: w.HasPoster, ImageVersion: w.ImagesAt,
				CreatedAt: w.CreatedAt, LastWatchedAt: w.LastWatchedAt,
			})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "matchingWorks",
		Method:      http.MethodGet,
		Path:        "/admin/anime/works/matching",
		Summary:     "Which works a filter finds, Traditional and Simplified Chinese alike",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *matchingWorksInput) (*matchingWorksOutput, error) {
		ids, err := s.deps.Anime.Matching(ctx, in.Q)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &matchingWorksOutput{}
		out.Body.IDs = ids
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "workSongs",
		Method:      http.MethodGet,
		Path:        "/admin/anime/works/{id}/songs",
		Summary:     "Each episode's opening and ending, and where each comes from",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *workIDInput) (*workSongsOutput, error) {
		list, err := s.deps.Anime.WorkSongs(ctx, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &workSongsOutput{Body: make([]EpisodeSongs, 0, len(list))}
		for _, e := range list {
			out.Body = append(out.Body, EpisodeSongs{ID: e.EpisodeID, Number: e.Number,
				Opening: toSongFound(e.Opening, e.OpeningFrom), Ending: toSongFound(e.Ending, e.EndingFrom)})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "renameWork",
		Method:        http.MethodPut,
		Path:          "/admin/anime/works/{id}/title",
		Summary:       "Set the title a work shows",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *renameWorkInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Anime.Rename(ctx, in.ID, in.Body.Title))
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "setWorkR18",
		Method:        http.MethodPut,
		Path:          "/admin/anime/works/{id}/r18",
		Summary:       "Mark a work R18 or not",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *workR18Input) (*struct{}, error) {
		return nil, toHTTP(s.deps.Anime.SetR18(ctx, in.ID, in.Body.R18))
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "refreshWork",
		Method:        http.MethodPost,
		Path:          "/admin/anime/works/{id}/refresh",
		Summary:       "Read a work's text and images again now",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *workIDInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Anime.Refresh(ctx, in.ID))
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "analyzeWork",
		Method:        http.MethodPost,
		Path:          "/admin/anime/works/{id}/analyze",
		Summary:       "Read the work's files again for previews",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, in *workIDInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Anime.Reanalyze(ctx, in.ID))
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "forgetMissingEpisodes",
		Method:      http.MethodPost,
		Path:        "/admin/anime/works/{id}/forget-missing",
		Summary:     "Take the files that are gone off the work's episodes",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *workIDInput) (*forgetMissingOutput, error) {
		n, err := s.deps.Anime.ForgetMissing(ctx, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &forgetMissingOutput{}
		out.Body.Episodes = n
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "workEpisodeFiles",
		Method:      http.MethodGet,
		Path:        "/admin/anime/works/{id}/episodes",
		Summary:     "The work's episodes that have a file",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *workIDInput) (*episodeFilesOutput, error) {
		list, err := s.deps.Anime.EpisodeFiles(ctx, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &episodeFilesOutput{Body: make([]AdminEpisodeFile, 0, len(list))}
		for _, e := range list {
			out.Body = append(out.Body, AdminEpisodeFile{ID: e.ID, Number: e.Number, Path: e.Path, SizeBytes: e.Size})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "removeEpisodeFile",
		Method:        http.MethodDelete,
		Path:          "/admin/anime/episodes/{id}/file",
		Summary:       "Take one episode's file out of the library",
		Description:   "The file moves to the library's trash, deleted for good after 30 days; the episode stays, without a file, and so does everyone's progress.",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *workIDInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Anime.RemoveEpisodeFile(ctx, in.ID))
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "removeWork",
		Method:        http.MethodDelete,
		Path:          "/admin/anime/works/{id}",
		Summary:       "Take a work out of the library",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *removeWorkInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Anime.RemoveWork(ctx, in.ID, in.DeleteFiles))
	})
}
