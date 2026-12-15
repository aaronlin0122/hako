package api

import (
	"context"
	"net"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/netpolicy"
)

type statusOutput struct {
	Body struct {
		Version       string `json:"version"`
		SetupRequired bool   `json:"setupRequired" doc:"No account exists yet"`
		Origin        string `json:"origin" enum:"loopback,lan,tailscale,public" doc:"Where this request comes from"`
		ForeignName   bool   `json:"foreignName" doc:"From home, but over plain HTTP under a name a site elsewhere could also use, so counted as public: the admin pages need this computer's address, its name or localhost"`
		PublicURL     string `json:"publicUrl" doc:"The address friends use, e.g. https://hako.example.com; empty while none is set. Links made for others start with it."`
		SuggestedRoot string `json:"suggestedRoot,omitempty" doc:"Before first-run setup, from this computer: a library root to offer, on the built-in drive with the most room; empty where there is none to offer."`
		HomeURL       string `json:"homeUrl,omitempty" doc:"For a request from this computer with no public address set: this computer's address on the home network, e.g. http://192.168.1.20:8080, for links made for others; empty when it has none."`
	}
}

type setupInput struct {
	UserAgent string `header:"User-Agent"`
	Body      struct {
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		Password    string `json:"password"`
		LibraryRoot string `json:"libraryRoot" doc:"Absolute path, e.g. D:\\Library"`
	}
}

type userWithCookieOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
	Body      User
}

func (s *server) registerSystem() {
	huma.Register(s.api, huma.Operation{
		OperationID: "getStatus",
		Method:      http.MethodGet,
		Path:        "/system/status",
		Summary:     "Version and whether first-run setup is needed",
		Tags:        []string{"system"},
	}, func(ctx context.Context, _ *struct{}) (*statusOutput, error) {
		required, err := s.deps.Auth.SetupRequired(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &statusOutput{}
		out.Body.Version = s.deps.Version
		out.Body.SetupRequired = required
		out.Body.Origin = string(reqInfo(ctx).origin)
		out.Body.ForeignName = reqInfo(ctx).foreignName
		out.Body.PublicURL = s.publicURL()
		if required && reqInfo(ctx).origin == netpolicy.Loopback {
			out.Body.SuggestedRoot = library.SuggestRoot()
		}
		if info := reqInfo(ctx); info.origin == netpolicy.Loopback && out.Body.PublicURL == "" {
			out.Body.HomeURL = homeURL(info.tls, netpolicy.LocalAddr(ctx))
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "setup",
		Method:      http.MethodPost,
		Path:        "/setup",
		Summary:     "Create the admin account and choose the library root (this computer only, once)",
		Tags:        []string{"system"},
	}, func(ctx context.Context, in *setupInput) (*userWithCookieOutput, error) {
		info := reqInfo(ctx)
		// The address typed must name this computer too: a web page whose
		// name points at 127.0.0.1 could otherwise make the browser here
		// create the admin before the owner does.
		if info.origin != netpolicy.Loopback || !loopbackHost(info.host) {
			return nil, toHTTP(errSetupLocalOnly)
		}
		required, err := s.deps.Auth.SetupRequired(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		if !required {
			return nil, toHTTP(auth.ErrAlreadySetUp)
		}
		if _, err := s.deps.Library.SetRoot(ctx, in.Body.LibraryRoot); err != nil {
			return nil, toHTTP(err)
		}
		u, err := s.deps.Auth.Setup(ctx, in.Body.Username, in.Body.DisplayName, in.Body.Password)
		if err != nil {
			return nil, toHTTP(err)
		}
		token, err := s.deps.Auth.StartSession(ctx, u.ID, client(ctx, in.UserAgent))
		if err != nil {
			return nil, toHTTP(err)
		}
		s.recordAs(ctx, u.ID, u.DisplayName, activity.Setup, u.Username, activity.Detail{})
		return &userWithCookieOutput{SetCookie: s.signInCookies(ctx, token, u.ID), Body: toUser(u)}, nil
	})
}

// loopbackHost reports whether a Host header names this computer by a
// loopback name or address.
func loopbackHost(host string) bool {
	name := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		name = h
	}
	name = strings.TrimSuffix(strings.ToLower(name), ".")
	if name == "localhost" || strings.HasSuffix(name, ".localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(name, "[]"))
	return ip != nil && ip.IsLoopback()
}

// homeURL is the address the home network reaches this server at, on the
// port the request came in on.
func homeURL(tls bool, local string) string {
	ip := netpolicy.HomeAddress()
	_, port, err := net.SplitHostPort(local)
	if ip == "" || err != nil {
		return ""
	}
	scheme := "http"
	if tls {
		scheme = "https"
	}
	return scheme + "://" + net.JoinHostPort(ip, port)
}
