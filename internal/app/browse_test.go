package app

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestBrowseThisComputer(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ep01.mkv"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "Season 01"), 0o755); err != nil {
		t.Fatal(err)
	}

	var top struct {
		Places []struct{ Kind, Path string }
	}
	w := admin.do("GET", "/api/admin/browse", nil)
	expect(t, w, http.StatusOK)
	if err := json.Unmarshal(w.Body.Bytes(), &top); err != nil || len(top.Places) < 2 || top.Places[0].Kind != "library" {
		t.Fatalf("places: %s", w.Body.String())
	}

	var l struct {
		Entries []struct {
			Name       string
			Dir, Video bool
		}
	}
	w = admin.do("GET", "/api/admin/browse?path="+url.QueryEscape(dir), nil)
	expect(t, w, http.StatusOK)
	if err := json.Unmarshal(w.Body.Bytes(), &l); err != nil || len(l.Entries) != 2 ||
		!l.Entries[0].Dir || !l.Entries[1].Video {
		t.Fatalf("listing: %s", w.Body.String())
	}
	expect(t, admin.do("GET", "/api/admin/browse?path="+url.QueryEscape(filepath.Join(dir, "gone")), nil),
		http.StatusNotFound)
	expect(t, (&client{t: t, h: h, remote: public, cookie: admin.cookie}).do("GET", "/api/admin/browse", nil),
		http.StatusForbidden)
}
