package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronlin0122/hako/internal/api"
)

// TestR18 hides what is marked R18 from those who may not see it, as if it
// were not there, and shows it to those who may.
func TestR18(t *testing.T) {
	deps := newDeps(t, nil)
	h := Handler(deps)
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
	work := fmt.Sprintf("/api/anime/works/%d", started.WorkID)
	ep := decode[struct{ Episodes []struct{ ID int64 } }](t, admin.do("GET", work, nil)).Episodes[0].ID
	expect(t, admin.do("PUT", fmt.Sprintf("/api/admin/anime/works/%d/r18", started.WorkID),
		map[string]bool{"r18": true}), http.StatusNoContent)

	// The admin publishes a resource marked R18.
	w = admin.do("POST", "/api/resources", map[string]any{"title": "畫集", "category": "other", "description": "",
		"note": "", "r18": true})
	expect(t, w, http.StatusCreated)
	res := fmt.Sprintf("/api/resources/%d", decode[struct{ ID int64 }](t, w).ID)
	w = admin.do("POST", res+"/uploads", map[string]any{"name": "a.txt", "size": 2})
	expect(t, w, http.StatusOK)
	up := decode[struct{ ID int64 }](t, w).ID
	expect(t, admin.do("PUT", fmt.Sprintf("%s/uploads/%d?offset=0", res, up), rawBody("hi")), http.StatusOK)
	expect(t, admin.do("POST", res+"/submit", nil), http.StatusOK)

	friend := inviteFriend(t, h, admin, "ming", true)
	q := "/api/search?q=" + url.QueryEscape("測試")
	type found struct {
		Works     []struct{ ID int64 }
		Resources []struct{ ID int64 }
	}
	hidden := func() {
		t.Helper()
		if body := friend.do("GET", "/api/anime/home", nil).Body.String(); strings.Contains(body, "測試") {
			t.Fatalf("home shows the work: %s", body)
		}
		for _, path := range []string{work, work + "/poster", fmt.Sprintf("/api/anime/episodes/%d/video", ep),
			fmt.Sprintf("/api/anime/episodes/%d/playback", ep), res} {
			expect(t, friend.do("GET", path, nil), http.StatusNotFound)
		}
		if f := decode[found](t, friend.do("GET", q, nil)); len(f.Works) != 0 {
			t.Fatalf("search finds the work: %+v", f)
		}
		if body := friend.do("GET", "/api/resources", nil).Body.String(); strings.Contains(body, "畫集") ||
			!strings.Contains(body, `"other":0`) {
			t.Fatalf("the wall shows the resource: %s", body)
		}
	}
	hidden()
	// Watched before, a work marked later leaves the history too.
	expect(t, admin.do("PUT", fmt.Sprintf("/api/admin/anime/works/%d/r18", started.WorkID),
		map[string]bool{"r18": false}), http.StatusNoContent)
	expect(t, friend.do("PUT", fmt.Sprintf("/api/anime/episodes/%d/progress", ep),
		map[string]any{"position": 5, "duration": 1440}), http.StatusNoContent)
	expect(t, admin.do("PUT", fmt.Sprintf("/api/admin/anime/works/%d/r18", started.WorkID),
		map[string]bool{"r18": true}), http.StatusNoContent)
	hidden()
	if body := friend.do("GET", "/api/anime/history", nil).Body.String(); strings.Contains(body, "測試") {
		t.Fatalf("history shows the work: %s", body)
	}

	// Let see R18, the friend finds both, marked.
	users := decode[[]struct {
		ID       int64
		Username string
	}](t, admin.do("GET", "/api/admin/users", nil))
	var mingID int64
	for _, u := range users {
		if u.Username == "ming" {
			mingID = u.ID
		}
	}
	expect(t, admin.do("PUT", fmt.Sprintf("/api/admin/users/%d/roles", mingID), map[string]any{"roles": roleOf(t, admin, map[string]any{
		"anime": "view", "resources": "view", "manga": "none", "r18": true, "canUpload": false, "uploadQuotaBytes": 0,
	})}), http.StatusOK)
	if body := friend.do("GET", "/api/anime/home", nil).Body.String(); !strings.Contains(body, `"r18":true`) {
		t.Fatalf("home: %s", body)
	}
	expect(t, friend.do("GET", fmt.Sprintf("/api/anime/episodes/%d/playback", ep), nil), http.StatusOK)
	if !decode[struct{ R18 bool }](t, friend.do("GET", res, nil)).R18 {
		t.Fatal("the resource is not marked")
	}
	if f := decode[found](t, friend.do("GET", q, nil)); len(f.Works) != 1 {
		t.Fatalf("search: %+v", f)
	}

	// Covers start blurred; each person chooses.
	if !decode[struct{ BlurR18 bool }](t, friend.do("GET", "/api/auth/me", nil)).BlurR18 {
		t.Fatal("covers not blurred at first")
	}
	expect(t, friend.do("PUT", "/api/auth/blur-r18", map[string]bool{"blur": false}), http.StatusNoContent)
	if decode[struct{ BlurR18 bool }](t, friend.do("GET", "/api/auth/me", nil)).BlurR18 {
		t.Fatal("still blurred")
	}

	// A share link tells its page to ask for the visitor's age.
	w = admin.do("POST", res+"/shares", map[string]any{"expires": "7d"})
	expect(t, w, http.StatusCreated)
	token := decode[struct{ Token string }](t, w).Token
	stranger := &client{t: t, h: h, remote: public}
	if !decode[struct{ R18 bool }](t, stranger.do("GET", "/api/s/"+token, nil)).R18 {
		t.Fatal("the share link does not say R18")
	}
	// Pasted in a chat, it shows nothing of what it opens.
	r := httptest.NewRequest(http.MethodGet, "/s/"+token, nil)
	if p := api.Previews(deps)(r); p == nil || p.Title != "" || p.Description != "" || p.Image != "" {
		t.Fatalf("preview of an R18 link: %+v", p)
	}
}
