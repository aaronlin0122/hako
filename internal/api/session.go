package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

const sessionCookie = "hako_session"

// Over HTTPS the session cookie carries the __Host- prefix: the browser
// takes it only from this very host. A dynamic-DNS name shares its parent
// domain with strangers' routers, and a plain cookie could be planted by
// any of them for the whole domain, ahead of this site's own.
const hostSessionCookie = "__Host-" + sessionCookie

// The cookie itself lives long; whether the session is still valid is decided
// on the server, which slides its expiry on use.
const cookieMaxAge = 400 * 24 * time.Hour

// cookies reads a Cookie header, skipping cookies it cannot read: one
// malformed cookie, set by another site on the same address, must not hide
// the rest.
func cookies(header string) []*http.Cookie {
	r := http.Request{Header: http.Header{"Cookie": {header}}}
	return r.Cookies()
}

// maxSessionCookies bounds the session cookies tried for one request.
const maxSessionCookies = 4

// sessionTokens lists the session tokens a request carries. There can be
// several: a cookie another site set for a parent domain is sent beside this
// site's own, and may come first. Over HTTPS only the host-only cookie
// counts: a plain one may have been planted by a forged plain-HTTP answer
// or a sibling under the same parent domain.
func sessionTokens(header string, secure bool) []string {
	name := sessionCookieName(secure)
	var all []string
	for _, c := range cookies(header) {
		if c.Name == name {
			all = append(all, c.Value)
		}
	}
	return all[:min(len(all), maxSessionCookies)]
}

func sessionCookieName(secure bool) string {
	if secure {
		return hostSessionCookie
	}
	return sessionCookie
}

func newSessionCookie(token string, secure bool) http.Cookie {
	return http.Cookie{
		Name:     sessionCookieName(secure),
		Value:    token,
		Path:     "/",
		MaxAge:   int(cookieMaxAge.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	}
}

// deviceCookie marks a browser its user signed in on (auth.DeviceToken):
// from it they sign in while a stranger keeps their account locked.
const deviceCookie = "hako_device"

func newDeviceCookie(token string, secure bool) http.Cookie {
	c := newSessionCookie(token, secure)
	c.Name = deviceCookie
	if secure {
		c.Name = "__Host-" + c.Name
	}
	return c
}

// deviceToken is the device cookie a request carries, under the name its
// scheme reads.
func deviceToken(header string, secure bool) string {
	name := newDeviceCookie("", secure).Name
	for _, c := range cookies(header) {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}

// signInCookies are what a browser gets on signing in: the session, and the
// mark that it is one its user signs in on.
func (s *server) signInCookies(ctx context.Context, token string, userID int64) []http.Cookie {
	return append([]http.Cookie{newSessionCookie(token, reqInfo(ctx).tls)}, s.deviceCookies(ctx, userID)...)
}

// deviceCookies marks this browser as one the user signed in on, or none
// when the mark cannot be made: the browser is then only not marked.
func (s *server) deviceCookies(ctx context.Context, userID int64) []http.Cookie {
	device, err := s.deps.Auth.DeviceToken(ctx, userID)
	if err != nil {
		slog.Warn("device token not made", "user", userID, "err", err)
		return nil
	}
	return []http.Cookie{newDeviceCookie(device, reqInfo(ctx).tls)}
}

// clearedSessionCookie ends the session cookie.
func clearedSessionCookie(secure bool) http.Cookie {
	c := newSessionCookie("", secure)
	c.MaxAge = -1
	return c
}
