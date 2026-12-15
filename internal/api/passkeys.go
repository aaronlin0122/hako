package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/netpolicy"
)

// errNoPasskeysHere is returned on addresses where browsers refuse
// passkeys: plain http, or an IP address instead of a name.
var errNoPasskeysHere = apperr.New(apperr.Conflict, "passkeys_not_here")

// passkeySite is the site a request came in on, if passkeys work there: the
// public HTTPS address, or localhost on this computer.
func (s *server) passkeySite(ctx context.Context) (auth.Site, error) {
	info := reqInfo(ctx)
	name := strings.ToLower(hostOnly(info.host))
	switch {
	case info.tls && s.deps.Public != nil && s.deps.Public.Host() != "" && name == s.deps.Public.Host():
		return auth.Site{RPID: name, Origin: "https://" + strings.ToLower(info.host)}, nil
	case !info.tls && name == "localhost" && info.origin == netpolicy.Loopback:
		return auth.Site{RPID: name, Origin: "http://" + strings.ToLower(info.host)}, nil
	default:
		return auth.Site{}, errNoPasskeysHere
	}
}

// PasskeyInfo is one of the viewer's passkeys.
type PasskeyInfo struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Site       string     `json:"site" doc:"The address it works on"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
}

func toPasskeyInfo(p auth.Passkey) PasskeyInfo {
	return PasskeyInfo{ID: p.ID, Name: p.Name, Site: p.RPID, CreatedAt: p.CreatedAt, LastUsedAt: p.LastUsedAt}
}

type passkeysOutput struct {
	Body struct {
		Here     string        `json:"here" doc:"The address passkeys are made for on this page; empty where they do not work"`
		Passkeys []PasskeyInfo `json:"passkeys"`
	}
}

// ceremonyOutput carries options for navigator.credentials.create or get,
// in WebAuthn's JSON form, and the token to send back with the answer.
type ceremonyOutput struct {
	Body struct {
		Options  map[string]any `json:"options"`
		Ceremony string         `json:"ceremony"`
	}
}

func newCeremonyOutput(options json.RawMessage, token string) (*ceremonyOutput, error) {
	out := &ceremonyOutput{}
	if err := json.Unmarshal(options, &out.Body.Options); err != nil {
		return nil, err
	}
	out.Body.Ceremony = token
	return out, nil
}

type finishPasskeyInput struct {
	Body struct {
		Ceremony   string         `json:"ceremony" minLength:"1" maxLength:"64"`
		Name       string         `json:"name" minLength:"1" maxLength:"40"`
		Credential map[string]any `json:"credential" doc:"PublicKeyCredential.toJSON()"`
	}
}

type passkeyOutput struct {
	Body PasskeyInfo
}

type passkeyLoginInput struct {
	UserAgent string `header:"User-Agent"`
	Body      struct {
		Ceremony   string         `json:"ceremony" minLength:"1" maxLength:"64"`
		Credential map[string]any `json:"credential" doc:"PublicKeyCredential.toJSON()"`
	}
}

func (s *server) registerPasskeys() {
	user := huma.Middlewares{s.requireUser}
	tags := []string{"account"}

	huma.Register(s.api, huma.Operation{
		OperationID: "listPasskeys",
		Method:      http.MethodGet,
		Path:        "/auth/passkeys",
		Summary:     "The viewer's passkeys, and whether this page can make one",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, _ *struct{}) (*passkeysOutput, error) {
		list, err := s.deps.Auth.Passkeys(ctx, currentUser(ctx).ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &passkeysOutput{}
		if site, err := s.passkeySite(ctx); err == nil {
			out.Body.Here = site.RPID
		}
		out.Body.Passkeys = make([]PasskeyInfo, 0, len(list))
		for _, p := range list {
			out.Body.Passkeys = append(out.Body.Passkeys, toPasskeyInfo(p))
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "beginPasskey",
		Method:      http.MethodPost,
		Path:        "/auth/passkeys/begin",
		Summary:     "Start adding a passkey on this address, with the viewer's password and, with two-step verification on, a code",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *identityInput) (*ceremonyOutput, error) {
		site, err := s.passkeySite(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		options, token, err := s.deps.Auth.BeginPasskey(ctx, currentUser(ctx).ID, in.Body.Password, in.Body.Code,
			client(ctx, in.UserAgent), site)
		if err != nil {
			return nil, toHTTP(err)
		}
		return newCeremonyOutput(options, token)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "finishPasskey",
		Method:      http.MethodPost,
		Path:        "/auth/passkeys/finish",
		Summary:     "Store the passkey the browser made",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *finishPasskeyInput) (*passkeyOutput, error) {
		raw, err := json.Marshal(in.Body.Credential)
		if err != nil {
			return nil, toHTTP(err)
		}
		p, err := s.deps.Auth.FinishPasskey(ctx, currentUser(ctx).ID, in.Body.Ceremony, in.Body.Name, raw)
		if err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.PasskeyAdded, p.Name)
		return &passkeyOutput{Body: toPasskeyInfo(*p)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "removePasskey",
		Method:        http.MethodDelete,
		Path:          "/auth/passkeys/{id}",
		Summary:       "Remove one of the viewer's passkeys",
		Tags:          tags,
		Middlewares:   user,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *deviceIDInput) (*struct{}, error) {
		name, err := s.deps.Auth.RemovePasskey(ctx, currentUser(ctx).ID, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.PasskeyRemoved, name)
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "beginPasskeyLogin",
		Method:      http.MethodPost,
		Path:        "/auth/passkey-login/begin",
		Summary:     "Start logging in with a passkey",
		Tags:        []string{"auth"},
	}, func(ctx context.Context, _ *struct{}) (*ceremonyOutput, error) {
		site, err := s.passkeySite(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		options, token, err := s.deps.Auth.BeginPasskeyLogin(site, client(ctx, ""))
		if err != nil {
			return nil, toHTTP(err)
		}
		return newCeremonyOutput(options, token)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "finishPasskeyLogin",
		Method:      http.MethodPost,
		Path:        "/auth/passkey-login/finish",
		Summary:     "Log in with the passkey the browser chose",
		Tags:        []string{"auth"},
	}, func(ctx context.Context, in *passkeyLoginInput) (*userWithCookieOutput, error) {
		raw, err := json.Marshal(in.Body.Credential)
		if err != nil {
			return nil, toHTTP(err)
		}
		token, u, err := s.deps.Auth.FinishPasskeyLogin(ctx, in.Body.Ceremony, raw, client(ctx, in.UserAgent))
		if err != nil {
			if errors.Is(err, auth.ErrPasskeyFailed) {
				s.recordFailure(ctx, "", activity.LoginFailed, activity.MethodPasskey)
			}
			return nil, toHTTP(err)
		}
		s.recordAs(ctx, u.ID, u.DisplayName, activity.Login, "", activity.Detail{Method: activity.MethodPasskey})
		return &userWithCookieOutput{SetCookie: s.signInCookies(ctx, token, u.ID), Body: toUser(u)}, nil
	})
}
