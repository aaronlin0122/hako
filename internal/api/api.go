// Package api defines hako's JSON API under /api. Operations are declared
// with huma, which also produces the OpenAPI document that the web client's
// TypeScript types are generated from.
package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/anime"
	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/backup"
	"github.com/aaronlin0122/hako/internal/ffmpeg"
	"github.com/aaronlin0122/hako/internal/files"
	"github.com/aaronlin0122/hako/internal/inbox"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/manga"
	"github.com/aaronlin0122/hako/internal/music"
	"github.com/aaronlin0122/hako/internal/netpolicy"
	"github.com/aaronlin0122/hako/internal/presence"
	"github.com/aaronlin0122/hako/internal/publicnet"
	"github.com/aaronlin0122/hako/internal/resources"
	"github.com/aaronlin0122/hako/internal/share"
	"github.com/aaronlin0122/hako/internal/tmdb"
	"github.com/aaronlin0122/hako/internal/update"
)

// Deps are the services the API calls into.
type Deps struct {
	Auth      *auth.Service
	Activity  *activity.Service
	Library   *library.Service
	Anime     *anime.Service
	Manga     *manga.Service
	Music     *music.Service
	Jobs      *jobs.Runner
	Resources *resources.Service
	Files     *files.Service
	Inbox     *inbox.Service
	Shares    *share.Service
	Public    *publicnet.Service
	TMDB      *tmdb.Client
	Backup    *backup.Service
	// Presence learns who is watching or transferring, so updates can wait.
	Presence *presence.Tracker
	// Restart restarts hako as it is; nil where it cannot restart itself.
	Restart func() error
	// FFmpeg is nil where hako does not manage ffmpeg itself.
	FFmpeg *ffmpeg.Manager
	// Update is nil where hako does not update itself (outside Windows).
	Update  *update.Manager
	Version string
	// DataDir is hako's own folder, whose disk is watched for space.
	DataDir string
}

// Prefix is where the API is mounted.
const Prefix = "/api"

type server struct {
	deps Deps
	api  huma.API
	// watches remembers when each person last had an episode's watch
	// recorded, so reloading the player does not record it again.
	watches watchLog
	// failures counts the failed logins logged, to bound how many a
	// stranger can add.
	failures failureLog
	// downloads remembers the downloads counted lately, so asking again
	// does not count again.
	downloads downloadLog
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
	s.api.UseMiddleware(s.withRequestInfo, s.trackTransfers)

	s.registerSystem()
	s.registerAuth()
	s.registerAdmin()
	s.registerRoles()
	s.registerAnime()
	s.registerSearch()
	s.registerPlayback()
	s.registerAnimeAdmin()
	s.registerManga()
	s.registerMangaAdmin()
	s.registerMusic()
	s.registerWorksAdmin()
	s.registerResources()
	s.registerResourceUploads()
	s.registerResourceFiles()
	s.registerShares()
	s.registerMangaShares()
	s.registerAnimeShares()
	s.registerResourcesAdmin()
	s.registerAccount()
	s.registerActivity()
	s.registerSecurity()
	s.registerTwoFactor()
	s.registerPasskeys()
	s.registerNetwork()
	s.registerFFmpeg()
	s.registerUpdate()
	s.registerBackup()
	s.registerJobs()
	s.registerAttention()
	s.registerBrowse()
	s.registerTMDB()
	s.registerWorkImages()
	s.registerInbox()
	s.registerFiles()
	return s.api
}

type ctxKey int

const (
	requestInfoKey ctxKey = iota
	userKey
	sessionKey
)

type requestInfo struct {
	// ip is the peer address without its port.
	ip     string
	origin netpolicy.Origin
	tls    bool
	// host is the Host header, port included when one was sent.
	host string
	// foreignName: from home, but under a name that does not show it, so
	// counted as from the internet.
	foreignName bool
	// device is the device cookie the request carries.
	device string
}

// origin is where a request came from. A page from elsewhere can have a
// browser at home send plain HTTP here under a name of the page's own
// whose address it turned to this computer's (DNS rebinding): such a
// request counts as from the internet, so it reaches no admin page and its
// wrong passwords lock as a stranger's do; foreign says so. Over HTTPS the
// certificate names hako's own address, so no other name gets that far;
// and HTTPS from this computer is a tunnel passing on a request for that
// name, from the internet even when it added no header to say so (a
// forwarded port, a site's rules stripping Cloudflare's), since a browser
// here reaches hako on its home names over plain HTTP.
func (s *server) origin(ctx huma.Context, header http.Header) (o netpolicy.Origin, foreign bool) {
	o = netpolicy.Classify(ctx.RemoteAddr(), netpolicy.LocalAddr(ctx.Context()), header)
	if o == netpolicy.Loopback && ctx.TLS() != nil {
		return netpolicy.Public, false
	}
	if o == netpolicy.Public || ctx.TLS() != nil || netpolicy.HomeHost(ctx.Host()) {
		return o, false
	}
	if s.deps.Public != nil {
		if public := s.deps.Public.Host(); public != "" && strings.EqualFold(hostOnly(ctx.Host()), public) {
			return o, false
		}
	}
	return netpolicy.Public, true
}

func (s *server) withRequestInfo(ctx huma.Context, next func(huma.Context)) {
	header := http.Header{}
	ctx.EachHeader(header.Add)
	ip := netpolicy.ClientIP(ctx.RemoteAddr(), netpolicy.LocalAddr(ctx.Context()), header)
	info := requestInfo{ip: ip, tls: ctx.TLS() != nil, host: ctx.Host()}
	info.device = deviceToken(ctx.Header("Cookie"), info.tls)
	info.origin, info.foreignName = s.origin(ctx, header)
	next(huma.WithValue(ctx, requestInfoKey, info))
}

// transferOps are downloads that may take long, and a share link's video
// file played whole (no progress is saved through a link to say someone
// watches); while one runs an update waits.
var transferOps = map[string]bool{
	"downloadResourceFile": true, "downloadResourceZip": true, "shareFile": true, "shareZip": true,
	"downloadEpisode": true, "zipWork": true, "downloadVolume": true, "zipManga": true,
	"shareAnimeDownload": true, "shareAnimeZip": true, "shareMangaDownload": true, "shareMangaZip": true,
	"shareAnimeVideo": true, "downloadLibraryFile": true, "downloadOwnLibraryFile": true, "downloadTrack": true,
}

func (s *server) trackTransfers(ctx huma.Context, next func(huma.Context)) {
	if s.deps.Presence != nil && transferOps[ctx.Operation().OperationID] {
		defer s.deps.Presence.Begin()()
	}
	next(ctx)
}

// touch records that the user is watching or uploading.
func (s *server) touch(ctx context.Context, kind string) {
	if s.deps.Presence != nil {
		s.deps.Presence.Touch(fmt.Sprintf("%s:%d", kind, currentUser(ctx).ID))
	}
}

func reqInfo(ctx context.Context) requestInfo {
	info, _ := ctx.Value(requestInfoKey).(requestInfo)
	return info
}

func currentUser(ctx context.Context) *auth.User {
	u, _ := ctx.Value(userKey).(*auth.User)
	return u
}

// currentSession is the token of the session the request came with.
func currentSession(ctx context.Context) string {
	token, _ := ctx.Value(sessionKey).(string)
	return token
}

// authenticate finds the session a request carries: the first of its
// session cookies that names a live one.
func (s *server) authenticate(ctx context.Context, cookieHeader string) (*auth.User, string, error) {
	for _, token := range sessionTokens(cookieHeader, reqInfo(ctx).tls) {
		u, err := s.deps.Auth.Authenticate(ctx, token)
		if err == nil {
			return u, token, nil
		}
		if !errors.Is(err, auth.ErrNotAuthenticated) {
			return nil, "", err
		}
	}
	return nil, "", auth.ErrNotAuthenticated
}

// requireUser lets the request through only with a valid session.
func (s *server) requireUser(ctx huma.Context, next func(huma.Context)) {
	u, token, err := s.authenticate(ctx.Context(), ctx.Header("Cookie"))
	switch {
	case errors.Is(err, auth.ErrNotAuthenticated):
		s.writeErr(ctx, auth.ErrNotAuthenticated)
		return
	case err != nil:
		// The session could not be read, which does not end it: a 401
		// would log the person out over a busy database.
		if ctx.Context().Err() == nil {
			slog.Error("authenticate", "err", err)
		}
		s.writeErr(ctx, apperr.ErrInternal)
		return
	}
	u.Away = !reqInfo(ctx.Context()).origin.AllowsAdmin()
	next(huma.WithValue(huma.WithValue(ctx, userKey, u), sessionKey, token))
}

// requireAdmin additionally requires the admin role and a request from this
// computer, the home network or Tailscale.
func (s *server) requireAdmin(ctx huma.Context, next func(huma.Context)) {
	if info := reqInfo(ctx.Context()); !info.origin.AllowsAdmin() {
		// From home under a name a page elsewhere could also use: the
		// admin needs only to open it at the address.
		if info.foreignName {
			s.writeErr(ctx, errAdminHost)
			return
		}
		s.writeErr(ctx, errAdminOrigin)
		return
	}
	s.requireUser(ctx, func(ctx huma.Context) {
		if u := currentUser(ctx.Context()); u == nil || !u.IsAdmin() {
			s.writeErr(ctx, errAdminOnly)
			return
		}
		next(ctx)
	})
}
