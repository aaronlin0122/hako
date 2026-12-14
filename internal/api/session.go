package api

import (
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

// sessionCredential is a session token a request carries, and whether it
// came in the host-only cookie.
type sessionCredential struct {
	token    string
	hostOnly bool
}

// maxSessionCookies bounds the session cookies tried for one request.
const maxSessionCookies = 4

// sessionTokens lists the session tokens a request carries, the
// host-only ones first. There can be several: a cookie another site set for
// a parent domain is sent beside this site's own, and may come first.
func sessionTokens(header string) []sessionCredential {
	var host, plain []sessionCredential
	for _, c := range cookies(header) {
		switch c.Name {
		case hostSessionCookie:
			host = append(host, sessionCredential{c.Value, true})
		case sessionCookie:
			plain = append(plain, sessionCredential{c.Value, false})
		}
	}
	all := append(host, plain...)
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

// clearedSessionCookies ends the session cookies a browser may hold: over
// HTTPS, the plain one from before the host-only one too.
func clearedSessionCookies(secure bool) []http.Cookie {
	c := newSessionCookie("", secure)
	c.MaxAge = -1
	if !secure {
		return []http.Cookie{c}
	}
	plain := newSessionCookie("", false)
	plain.Secure = true
	plain.MaxAge = -1
	return []http.Cookie{c, plain}
}
