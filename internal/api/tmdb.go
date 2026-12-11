package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

// TMDB says whether hako reads Traditional Chinese text from TMDB.
type TMDB struct {
	Configured bool `json:"configured" doc:"An API key is set; the key itself is never sent back"`
}

type tmdbOutput struct {
	Body TMDB
}

type setTMDBInput struct {
	Body struct {
		Key string `json:"key" maxLength:"500" doc:"A TMDB API key or read access token; empty removes it"`
	}
}

func (s *server) registerTMDB() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "getTMDB",
		Method:      http.MethodGet,
		Path:        "/admin/tmdb",
		Summary:     "Whether a TMDB key is set",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*tmdbOutput, error) {
		return &tmdbOutput{Body: TMDB{Configured: s.deps.TMDB.Configured(ctx)}}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "setTMDB",
		Method:      http.MethodPut,
		Path:        "/admin/tmdb",
		Summary:     "Check a TMDB key with TMDB and keep it, sealed; every work's text is then read again",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *setTMDBInput) (*tmdbOutput, error) {
		if err := s.deps.TMDB.SetKey(ctx, in.Body.Key); err != nil {
			return nil, toHTTP(err)
		}
		if err := s.deps.Anime.RefreshSoon(ctx); err != nil {
			return nil, toHTTP(err)
		}
		return &tmdbOutput{Body: TMDB{Configured: s.deps.TMDB.Configured(ctx)}}, nil
	})
}
