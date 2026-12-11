package app

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

// TestSearch finds works by title only for those who may watch anime.
func TestSearch(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	src := t.TempDir()
	video := filepath.Join(src, "[Sub] Test - 01.mp4")
	if err := os.WriteFile(video, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := admin.do("POST", "/api/admin/anime/import", map[string]any{"subjectId": 1, "title": "測試", "source": src,
		"mode": "copy", "items": []map[string]any{{"source": video, "number": 1}}})
	expect(t, w, http.StatusAccepted)
	started := decode[struct{ WorkID, JobID int64 }](t, w)
	waitJob(t, admin, started.JobID)
	w = admin.do("GET", fmt.Sprintf("/api/anime/works/%d", started.WorkID), nil)
	title := []rune(decode[struct{ Title string }](t, w).Title)
	part := url.QueryEscape(string(title[len(title)-1:]))

	type result struct {
		Works     []struct{ ID int64 }
		Resources []struct{ ID int64 }
	}
	w = admin.do("GET", "/api/search?q="+part, nil)
	expect(t, w, http.StatusOK)
	if r := decode[result](t, w); len(r.Works) != 1 || r.Works[0].ID != started.WorkID {
		t.Fatalf("admin search: %s", w.Body.String())
	}
	// Simplified finds Traditional and the other way round.
	w = admin.do("GET", "/api/search?q="+url.QueryEscape("测试"), nil)
	if r := decode[result](t, w); len(r.Works) != 1 {
		t.Fatalf("simplified search: %s", w.Body.String())
	}
	w = admin.do("GET", "/api/search?q=nothing-like-this", nil)
	if r := decode[result](t, w); len(r.Works) != 0 || len(r.Resources) != 0 {
		t.Fatalf("search for nothing: %s", w.Body.String())
	}

	watcher := inviteFriend(t, h, admin, "ming", true)
	if r := decode[result](t, watcher.do("GET", "/api/search?q="+part, nil)); len(r.Works) != 1 {
		t.Fatal("a friend who may watch should find the work")
	}
	other := inviteFriend(t, h, admin, "hua", false)
	w = other.do("GET", "/api/search?q="+part, nil)
	expect(t, w, http.StatusOK)
	if r := decode[result](t, w); len(r.Works) != 0 {
		t.Fatalf("a friend who may not watch found works: %s", w.Body.String())
	}
	w = admin.do("GET", "/api/search?q=", nil)
	if r := decode[result](t, w); len(r.Works) != 0 || len(r.Resources) != 0 {
		t.Fatalf("empty search: %s", w.Body.String())
	}
}
