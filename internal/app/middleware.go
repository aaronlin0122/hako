package app

import (
	"net/http"
	"net/url"
)

// securityHeaders sets headers that apply to every response.
func securityHeaders(next http.Handler) http.Handler {
	// lain.bgm.tv serves the thumbnails in the admin's Bangumi search.
	const csp = "default-src 'self'; " +
		"img-src 'self' data: blob: https://lain.bgm.tv; " +
		"media-src 'self' blob:; " +
		"style-src 'self' 'unsafe-inline'; " +
		// libass runs as WebAssembly; hls.js and the subtitle renderer use workers.
		"script-src 'self' 'wasm-unsafe-eval'; " +
		"worker-src 'self' blob:; " +
		"connect-src 'self'; " +
		"frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

// sameOrigin rejects state-changing requests that a browser sent from another
// site. Together with SameSite=Lax cookies this is hako's CSRF protection.
// Requests without these headers (curl, scripts) carry no browser cookies
// from another site and are let through.
func sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "cross-site request refused", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host != r.Host {
				http.Error(w, "cross-origin request refused", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
