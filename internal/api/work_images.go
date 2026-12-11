package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/tmdb"
)

// TMDBImage is a poster or backdrop a work can show. Its file goes after
// https://image.tmdb.org/t/p/<size>.
type TMDBImage struct {
	File     string  `json:"file" doc:"TMDB's path, e.g. /abc.jpg"`
	Language string  `json:"language" doc:"ISO 639-1 code of the text on it; empty for none"`
	Rating   float64 `json:"rating"`
	Votes    int     `json:"votes"`
}

// WorkImages are a work's choices of poster and backdrop.
type WorkImages struct {
	Posters   []TMDBImage `json:"posters" doc:"Best rated first; empty without a TMDB key or match"`
	Backdrops []TMDBImage `json:"backdrops"`
	Bangumi   string      `json:"bangumiPoster" doc:"Address of Bangumi's cover; empty when it has none or could not be reached"`
	Poster    string      `json:"poster" doc:"The poster shown; empty for Bangumi's"`
	Backdrop  string      `json:"backdrop" doc:"The backdrop shown; empty for none"`
	Custom    bool        `json:"custom" doc:"The admin chose them; refreshes keep them"`
}

type workImagesOutput struct {
	Body WorkImages
}

type chooseImagesInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Poster   string `json:"poster" maxLength:"200" doc:"One of posters, or empty for Bangumi's"`
		Backdrop string `json:"backdrop" maxLength:"200" doc:"One of backdrops, or empty for none"`
	}
}

func toTMDBImages(list []tmdb.Image) []TMDBImage {
	out := make([]TMDBImage, 0, len(list))
	for _, i := range list {
		out = append(out, TMDBImage{File: i.File, Language: i.Language, Rating: i.Rating, Votes: i.Votes})
	}
	return out
}

func (s *server) workImages(ctx context.Context, id int64) (*workImagesOutput, error) {
	imgs, err := s.deps.Anime.Images(ctx, id)
	if err != nil {
		return nil, toHTTP(err)
	}
	return &workImagesOutput{Body: WorkImages{Posters: toTMDBImages(imgs.Posters), Backdrops: toTMDBImages(imgs.Backdrops),
		Bangumi: imgs.BangumiPoster, Poster: imgs.Poster, Backdrop: imgs.Backdrop, Custom: imgs.Custom}}, nil
}

func (s *server) registerWorkImages() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "getWorkImages",
		Method:      http.MethodGet,
		Path:        "/admin/anime/works/{id}/images",
		Summary:     "The posters and backdrops TMDB has for a work, and which it shows",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *idInput) (*workImagesOutput, error) {
		return s.workImages(ctx, in.ID)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "chooseWorkImages",
		Method:      http.MethodPut,
		Path:        "/admin/anime/works/{id}/images",
		Summary:     "Show another poster and backdrop, kept through refreshes",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *chooseImagesInput) (*workImagesOutput, error) {
		if err := s.deps.Anime.ChooseImages(ctx, in.ID, in.Body.Poster, in.Body.Backdrop); err != nil {
			return nil, toHTTP(err)
		}
		return s.workImages(ctx, in.ID)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "defaultWorkImages",
		Method:      http.MethodDelete,
		Path:        "/admin/anime/works/{id}/images",
		Summary:     "Go back to the poster and backdrop hako picks",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *idInput) (*workImagesOutput, error) {
		if err := s.deps.Anime.DefaultImages(ctx, in.ID); err != nil {
			return nil, toHTTP(err)
		}
		return s.workImages(ctx, in.ID)
	})
}
