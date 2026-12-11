package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

// Appearance is the look the admin chooses for everyone.
type Appearance struct {
	Accent string `json:"accent" enum:"vermilion,blue,teal,purple,pink" doc:"Colour of buttons, links and the player's progress"`
}

type appearanceInput struct {
	Body Appearance
}

type appearanceOutput struct {
	Body Appearance
}

func (s *server) registerAppearance() {
	huma.Register(s.api, huma.Operation{
		OperationID: "setAppearance",
		Method:      http.MethodPut,
		Path:        "/admin/appearance",
		Summary:     "Change the accent colour everyone sees",
		Tags:        []string{"admin"},
		Middlewares: huma.Middlewares{s.requireAdmin},
	}, func(ctx context.Context, in *appearanceInput) (*appearanceOutput, error) {
		if err := s.deps.Appearance.SetAccent(ctx, in.Body.Accent); err != nil {
			return nil, toHTTP(err)
		}
		return &appearanceOutput{Body: in.Body}, nil
	})
}
