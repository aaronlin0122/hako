package app

import (
	"net/http"
	"net/url"

	"github.com/aaronlin0122/hako/internal/netpolicy"
	"github.com/aaronlin0122/hako/internal/publicnet"
)

// httpsFromInternet keeps the internet on HTTPS. Plain HTTP is for this
// computer, the home network and Tailscale; a request from the internet that
// reaches it anyway (a forwarded port, say) is sent to the public HTTPS
// address, or refused while there is none. HTTPS responses tell browsers
// to stay on HTTPS.
func httpsFromInternet(public *publicnet.Service, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS != nil {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
			next.ServeHTTP(w, r)
			return
		}
		if netpolicy.Classify(r.RemoteAddr, netpolicy.LocalAddr(r.Context()), r.Header.Get) != netpolicy.Public {
			next.ServeHTTP(w, r)
			return
		}
		if public != nil && public.Host() != "" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			http.Redirect(w, r, "https://"+public.Host()+r.URL.RequestURI(), http.StatusPermanentRedirect)
			return
		}
		http.Error(w, "請用 https 連線", http.StatusForbidden)
	})
}

// securityHeaders sets headers that apply to every response.
func securityHeaders(next http.Handler) http.Handler {
	// lain.bgm.tv serves the thumbnails in the admin's Bangumi search.
	const csp = "default-src 'self'; " +
		"img-src 'self' data: blob: https://lain.bgm.tv https://image.tmdb.org; " +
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
