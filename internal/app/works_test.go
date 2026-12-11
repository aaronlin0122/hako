package app

import (
	"fmt"
	"image"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// TestManageWorks lists, renames and removes a work through the API.
func TestManageWorks(t *testing.T) {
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

	w = admin.do("GET", "/api/admin/anime/works", nil)
	expect(t, w, http.StatusOK)
	works := decode[[]struct {
		ID        int64
		Title     string
		Episodes  int
		SizeBytes int64
	}](t, w)
	if len(works) != 1 || works[0].ID != started.WorkID || works[0].Episodes != 1 || works[0].SizeBytes != 10 {
		t.Fatalf("works: %s", w.Body.String())
	}

	// Tiles get the poster scaled down; the work page the whole one.
	poster := fmt.Sprintf("/api/anime/works/%d/poster", started.WorkID)
	for query, want := range map[string]int{"": 900, "?size=small": 400} {
		w := admin.do("GET", poster+query, nil)
		expect(t, w, http.StatusOK)
		if cfg, _, err := image.DecodeConfig(w.Body); err != nil || cfg.Width != want {
			t.Errorf("poster%s: %d wide, %v; want %d", query, cfg.Width, err, want)
		}
	}

	friend := inviteFriend(t, h, admin, "ming", true)
	path := fmt.Sprintf("/api/admin/anime/works/%d", started.WorkID)
	expect(t, friend.do("GET", "/api/admin/anime/works", nil), http.StatusForbidden)
	expect(t, friend.do("DELETE", path, nil), http.StatusForbidden)

	expect(t, admin.do("PUT", path+"/title", map[string]any{"title": "新名字"}), http.StatusNoContent)
	w = admin.do("GET", fmt.Sprintf("/api/anime/works/%d", started.WorkID), nil)
	if decode[struct{ Title string }](t, w).Title != "新名字" {
		t.Fatalf("renamed: %s", w.Body.String())
	}
	expect(t, admin.do("PUT", "/api/admin/anime/works/999/title", map[string]any{"title": "x"}), http.StatusNotFound)
	// Without ffmpeg there is nothing to analyze with.
	expect(t, admin.do("POST", path+"/analyze", nil), http.StatusServiceUnavailable)

	expect(t, admin.do("DELETE", path+"?deleteFiles=true", nil), http.StatusNoContent)
	expect(t, admin.do("GET", fmt.Sprintf("/api/anime/works/%d", started.WorkID), nil), http.StatusNotFound)
	if _, err := os.Stat(video); err != nil {
		t.Fatalf("the source of a copy was touched: %v", err)
	}
}
