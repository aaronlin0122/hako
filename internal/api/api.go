// Package api defines hako's JSON API under /api. Operations are declared
// with huma, which also produces the OpenAPI document that the web client's
// TypeScript types are generated from.
package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/anime"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/inbox"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/netpolicy"
	"github.com/aaronlin0122/hako/internal/publicnet"
	"github.com/aaronlin0122/hako/internal/resources"
	"github.com/aaronlin0122/hako/internal/share"
)

// Deps are the services the API calls into.
type Deps struct {
	Auth      *auth.Service
	Activity  *activity.Service
	Library   *library.Service
	Anime     *anime.Service
	Jobs      *jobs.Runner
	Resources *resources.Service
	Inbox     *inbox.Service
	Shares    *share.Service
	Public    *publicnet.Service
	Version   string
}

// Prefix is where the API is mounted.
const Prefix = "/api"

type server struct {
	deps Deps
	api  huma.API
}

// New registers every operation on mux under Prefix and returns the API so
// its OpenAPI document can be read.
// Handlers always return a list, never null, so say so in the schema.
func init() { huma.DefaultArrayNullable = false }

func New(mux *http.ServeMux, deps Deps) huma.API {
	cfg := huma.DefaultConfig("hako", deps.Version)
	cfg.CreateHooks = nil // no $schema fields or Link headers in responses
	cfg.DocsPath = ""
	cfg.SchemasPath = ""
	cfg.OpenAPIPath = "/openapi"

	s := &server{deps: deps}
	s.api = humago.NewWithPrefix(mux, Prefix, cfg)
	s.api.UseMiddleware(s.withRequestInfo)

	s.registerSystem()
	s.registerAuth()
	s.registerAdmin()
	s.registerAnime()
	s.registerPlayback()
	s.registerAnimeAdmin()
	s.registerResources()
	s.registerShares()
	s.registerResourcesAdmin()
	s.registerAccount()
	s.registerActivity()
	s.registerSecurity()
	s.registerTwoFactor()
	s.registerPasskeys()
	s.registerNetwork()
	s.registerInbox()
	return s.api
}

type ctxKey int

const (
	requestInfoKey ctxKey = iota
	userKey
)

type requestInfo struct {
	// ip is the peer address without its port.
	ip     string
	origin netpolicy.Origin
	tls    bool
	// host is the Host header, port included when one was sent.
	host string
}

func (s *server) withRequestInfo(ctx huma.Context, next func(huma.Context)) {
	ip, _, err := net.SplitHostPort(ctx.RemoteAddr())
	if err != nil {
		ip = ctx.RemoteAddr()
	}
	info := requestInfo{
		ip:     ip,
		origin: netpolicy.Classify(ctx.RemoteAddr()),
		tls:    ctx.TLS() != nil,
		host:   ctx.Host(),
	}
	next(huma.WithValue(ctx, requestInfoKey, info))
}

func reqInfo(ctx context.Context) requestInfo {
	info, _ := ctx.Value(requestInfoKey).(requestInfo)
	return info
}

func currentUser(ctx context.Context) *auth.User {
	u, _ := ctx.Value(userKey).(*auth.User)
	return u
}

// requireUser lets the request through only with a valid session.
func (s *server) requireUser(ctx huma.Context, next func(huma.Context)) {
	u, err := s.deps.Auth.Authenticate(ctx.Context(), sessionToken(ctx.Header("Cookie")))
	if err != nil {
		if !errors.Is(err, auth.ErrNotAuthenticated) {
			slog.Error("authenticate", "err", err)
		}
		huma.WriteErr(s.api, ctx, http.StatusUnauthorized, auth.ErrNotAuthenticated.Error())
		return
	}
	next(huma.WithValue(ctx, userKey, u))
}

// requireAdmin additionally requires the admin role and a request from this
// computer, the home network or Tailscale.
func (s *server) requireAdmin(ctx huma.Context, next func(huma.Context)) {
	if !netpolicy.Classify(ctx.RemoteAddr()).AllowsAdmin() {
		huma.WriteErr(s.api, ctx, http.StatusForbidden, "後台只能從家中網路或 Tailscale 開啟")
		return
	}
	s.requireUser(ctx, func(ctx huma.Context) {
		if u := currentUser(ctx.Context()); u == nil || !u.IsAdmin() {
			huma.WriteErr(s.api, ctx, http.StatusForbidden, "需要管理員權限")
			return
		}
		next(ctx)
	})
}

// toHTTP turns a service error into an HTTP error. Unexpected errors are
// logged and reported without detail.
func toHTTP(err error) error {
	if mapped, ok := playbackHTTPError(err); ok {
		return mapped
	}
	if mapped, ok := animeHTTPError(err); ok {
		return mapped
	}
	if mapped, ok := resourcesHTTPError(err); ok {
		return mapped
	}
	switch {
	case err == nil:
		return nil
	case errors.As(err, new(*auth.LockedError)):
		var locked *auth.LockedError
		errors.As(err, &locked)
		minutes := locked.Minutes(time.Now())
		return huma.ErrorWithHeaders(
			huma.NewError(http.StatusTooManyRequests, fmt.Sprintf("登入失敗太多次，請 %d 分鐘後再試", minutes)),
			http.Header{"Retry-After": {strconv.Itoa(minutes * 60)}})
	case errors.Is(err, auth.ErrInvalidCredentials), errors.Is(err, auth.ErrNotAuthenticated):
		return huma.Error401Unauthorized(err.Error())
	case errors.Is(err, auth.ErrAlreadySetUp), errors.Is(err, auth.ErrUsernameTaken),
		errors.Is(err, auth.ErrCannotDisableAdmin), errors.Is(err, auth.ErrCannotChangeAdmin):
		return huma.Error409Conflict(err.Error())
	case errors.Is(err, auth.ErrInvalidUsername), errors.Is(err, auth.ErrInvalidDisplayName),
		errors.Is(err, auth.ErrPasswordTooShort), errors.Is(err, auth.ErrPasswordTooLong),
		errors.Is(err, auth.ErrInvalidNote), errors.Is(err, library.ErrRootNotAbsolute),
		errors.Is(err, library.ErrSourceIsLibrary), errors.Is(err, library.ErrMoveOnly),
		errors.Is(err, auth.ErrWrongPassword), errors.Is(err, auth.ErrInvalidLifetime):
		return huma.Error422UnprocessableEntity(err.Error())
	case errors.Is(err, inbox.ErrNotListed):
		return huma.Error404NotFound(err.Error())
	case errors.Is(err, auth.ErrTwoFactorAdminOnly):
		return huma.Error403Forbidden(err.Error())
	case errors.Is(err, auth.ErrTwoFactorOn), errors.Is(err, auth.ErrTwoFactorOff),
		errors.Is(err, auth.ErrTwoFactorNotSetUp):
		return huma.Error409Conflict(err.Error())
	case errors.Is(err, auth.ErrWrongCode), errors.Is(err, auth.ErrPasskeyName):
		return huma.Error422UnprocessableEntity(err.Error())
	case errors.Is(err, auth.ErrPasskeyFailed):
		return huma.Error401Unauthorized(err.Error())
	case errors.Is(err, errNoPasskeysHere):
		return huma.Error409Conflict(err.Error())
	case errors.Is(err, auth.ErrPasskeyBusy):
		return huma.Error503ServiceUnavailable(err.Error())
	case errors.Is(err, auth.ErrWrongCode):
		return huma.Error422UnprocessableEntity(err.Error())
	case errors.Is(err, auth.ErrInviteInvalid), errors.Is(err, auth.ErrResetInvalid),
		errors.Is(err, auth.ErrChallengeInvalid):
		return huma.Error410Gone(err.Error())
	case errors.Is(err, auth.ErrUserNotFound), errors.Is(err, auth.ErrSessionNotFound),
		errors.Is(err, auth.ErrPasskeyNotFound):
		return huma.Error404NotFound(err.Error())
	default:
		slog.Error("request failed", "err", err)
		return huma.Error500InternalServerError("伺服器發生錯誤，詳情請看紀錄檔")
	}
}

// errorsIs reports whether err matches any of targets.
func errorsIs(err error, targets ...error) bool {
	for _, t := range targets {
		if errors.Is(err, t) {
			return true
		}
	}
	return false
}
