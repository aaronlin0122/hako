package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
)

// TwoFactor is the viewer's two-step verification status.
type TwoFactor struct {
	Available    bool `json:"available" doc:"Whether this account may turn it on (the admin only, for now)"`
	Enabled      bool `json:"enabled"`
	RecoveryLeft int  `json:"recoveryLeft" doc:"Unused recovery codes"`
}

type twoFactorOutput struct {
	Body TwoFactor
}

type twoFactorSetupOutput struct {
	Body struct {
		Key string `json:"key" doc:"The base32 key, for typing into the app by hand"`
		URI string `json:"uri" doc:"otpauth:// link, shown as a QR code"`
	}
}

type twoFactorCodeInput struct {
	Body struct {
		Code string `json:"code" minLength:"1" maxLength:"20"`
	}
}

type passwordInput struct {
	UserAgent string `header:"User-Agent"`
	Body      struct {
		Password string `json:"password" maxLength:"256"`
	}
}

// identityInput is the password, and with two-step verification on, a
// code from the app or a recovery code.
type identityInput struct {
	UserAgent string `header:"User-Agent"`
	Body      struct {
		Password string `json:"password" maxLength:"256"`
		Code     string `json:"code,omitempty" maxLength:"20" doc:"Needed with two-step verification on"`
	}
}

type recoveryCodesOutput struct {
	Body struct {
		Codes []string `json:"codes" doc:"Shown once; each works one time"`
	}
}

func (s *server) registerTwoFactor() {
	user := huma.Middlewares{s.requireUser}
	tags := []string{"account"}

	huma.Register(s.api, huma.Operation{
		OperationID: "getTwoFactor",
		Method:      http.MethodGet,
		Path:        "/auth/two-factor",
		Summary:     "Whether two-step verification is on",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, _ *struct{}) (*twoFactorOutput, error) {
		u := currentUser(ctx)
		st, err := s.deps.Auth.TwoFactor(ctx, u.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &twoFactorOutput{Body: TwoFactor{Available: u.IsAdmin(), Enabled: st.Enabled,
			RecoveryLeft: st.RecoveryLeft}}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "beginTwoFactor",
		Method:      http.MethodPost,
		Path:        "/auth/two-factor/setup",
		Summary:     "Make a new key to add to an authenticator app, with the viewer's password",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *passwordInput) (*twoFactorSetupOutput, error) {
		setup, err := s.deps.Auth.BeginTwoFactor(ctx, currentUser(ctx).ID, in.Body.Password, client(ctx, in.UserAgent))
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &twoFactorSetupOutput{}
		out.Body.Key, out.Body.URI = setup.Key, setup.URI
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "enableTwoFactor",
		Method:      http.MethodPost,
		Path:        "/auth/two-factor/enable",
		Summary:     "Turn two-step verification on with a code from the app",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *twoFactorCodeInput) (*recoveryCodesOutput, error) {
		codes, err := s.deps.Auth.EnableTwoFactor(ctx, currentUser(ctx).ID, in.Body.Code, currentSession(ctx))
		if err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.TwoFactorEnabled, "")
		out := &recoveryCodesOutput{}
		out.Body.Codes = codes
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "disableTwoFactor",
		Method:        http.MethodPost,
		Path:          "/auth/two-factor/disable",
		Summary:       "Turn two-step verification off",
		Tags:          tags,
		Middlewares:   user,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *identityInput) (*struct{}, error) {
		if err := s.deps.Auth.DisableTwoFactor(ctx, currentUser(ctx).ID, in.Body.Password, in.Body.Code,
			client(ctx, in.UserAgent)); err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.TwoFactorDisabled, "")
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "newRecoveryCodes",
		Method:      http.MethodPost,
		Path:        "/auth/two-factor/recovery-codes",
		Summary:     "Replace the recovery codes",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *identityInput) (*recoveryCodesOutput, error) {
		codes, err := s.deps.Auth.NewRecoveryCodes(ctx, currentUser(ctx).ID, in.Body.Password, in.Body.Code,
			client(ctx, in.UserAgent))
		if err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.RecoveryCodesRenewed, "")
		out := &recoveryCodesOutput{}
		out.Body.Codes = codes
		return out, nil
	})
}
