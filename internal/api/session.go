package api

import (
	"net/http"
	"time"
)

const sessionCookie = "hako_session"

// The cookie itself lives long; whether the session is still valid is decided
// on the server, which slides its expiry on use.
const cookieMaxAge = 400 * 24 * time.Hour

func sessionToken(cookieHeader string) string {
	cookies, err := http.ParseCookie(cookieHeader)
	if err != nil {
		return ""
	}
	for _, c := range cookies {
		if c.Name == sessionCookie {
			return c.Value
		}
	}
	return ""
}

func newSessionCookie(token string, secure bool) http.Cookie {
	return http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(cookieMaxAge.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	}
}

func clearedSessionCookie(secure bool) http.Cookie {
	c := newSessionCookie("", secure)
	c.MaxAge = -1
	return c
}
