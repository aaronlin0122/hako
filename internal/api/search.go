package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/danielgtaylor/huma/v2"
)

// searchLimit is how many of each kind a search returns.
const searchLimit = 8

type findInput struct {
	Q string `query:"q" maxLength:"100" doc:"Empty finds nothing"`
}

type findOutput struct {
	Body struct {
		Works     []WorkCard     `json:"works" doc:"Empty for users who may not watch anime"`
		Manga     []MangaCard    `json:"manga" doc:"Empty for users who may not read manga"`
		Resources []ResourceCard `json:"resources"`
	}
}

func (s *server) registerSearch() {
	huma.Register(s.api, huma.Operation{
		OperationID: "search",
		Method:      http.MethodGet,
		Path:        "/search",
		Summary:     "Works, manga and published resources whose names contain q",
		Tags:        []string{"search"},
		Middlewares: huma.Middlewares{s.requireUser},
	}, func(ctx context.Context, in *findInput) (*findOutput, error) {
		q := strings.TrimSpace(in.Q)
		out := &findOutput{}
		out.Body.Works = []WorkCard{}
		u := currentUser(ctx)
		if q != "" && u.Can(auth.KindAnime, auth.AccessView) {
			works, err := s.deps.Anime.Find(ctx, q, searchLimit, u.SeesR18())
			if err != nil {
				return nil, toHTTP(err)
			}
			for _, w := range works {
				out.Body.Works = append(out.Body.Works, toWorkCard(w))
			}
		}
		out.Body.Manga = []MangaCard{}
		if q != "" && u.Can(auth.KindManga, auth.AccessView) {
			found, err := s.deps.Manga.Find(ctx, q, searchLimit, u.SeesR18())
			if err != nil {
				return nil, toHTTP(err)
			}
			for _, c := range found {
				out.Body.Manga = append(out.Body.Manga, toMangaCard(c))
			}
		}
		out.Body.Resources = []ResourceCard{}
		if q != "" && u.Can(auth.KindResources, auth.AccessView) {
			list, err := s.deps.Resources.Search(ctx, q, searchLimit, u.SeesR18())
			if err != nil {
				return nil, toHTTP(err)
			}
			out.Body.Resources = toResourceCards(currentUser(ctx), list)
		}
		return out, nil
	})
}
