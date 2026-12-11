package app

import (
	"net/http"
	"strings"
	"testing"
)

func TestTMDBKeySetting(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	w := admin.do("GET", "/api/admin/tmdb", nil)
	expect(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"configured":false`) {
		t.Fatalf("tmdb: %s", w.Body.String())
	}
	expect(t, admin.do("PUT", "/api/admin/tmdb", map[string]string{"key": ""}), http.StatusOK)
	expect(t, (&client{t: t, h: h, remote: public, cookie: admin.cookie}).do("GET", "/api/admin/tmdb", nil),
		http.StatusForbidden)
}
