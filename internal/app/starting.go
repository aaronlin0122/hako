package app

import (
	"encoding/json"
	"net/http"
	"sync/atomic"
)

// site is what the web port serves: while hako starts, only that it is
// starting; then the site itself. The port is opened first, so an update
// that waits for the new version to answer can tell a start with much to
// do once (a data folder to make private, a database to migrate) from one
// that failed.
type site struct{ h atomic.Pointer[http.Handler] }

func newSite(version string) *site {
	s := &site{}
	s.set(starting(version))
	return s
}

func (s *site) set(h http.Handler) { s.h.Store(&h) }

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) { (*s.h.Load()).ServeHTTP(w, r) }

// starting answers the status as the version that is starting, and
// everything else with 503 until the site is up.
func starting(version string) http.Handler {
	status, _ := json.Marshal(struct {
		Version  string `json:"version"`
		Starting bool   `json:"starting"`
	}{version, true})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodGet && r.URL.Path == "/api/system/status" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(status)
			return
		}
		w.Header().Set("Retry-After", "5")
		w.WriteHeader(http.StatusServiceUnavailable)
	})
}
