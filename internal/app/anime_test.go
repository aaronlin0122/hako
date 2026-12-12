package app

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/bangumi"
)

// fakeBangumi serves subject 1 with three episodes.
func fakeBangumi(t *testing.T) *bangumi.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v0/search/subjects":
			fmt.Fprint(w, `{"data":[{"id":1,"name":"Test","name_cn":"測試","date":"2024-04-05","eps":3}]}`)
		case "/v0/subjects/1":
			fmt.Fprint(w, `{"id":1,"name":"Test","name_cn":"測試","date":"2024-04-05","eps":3,
				"images":{"large":"https://lain.bgm.tv/pic/cover/l/1.jpg"}}`)
		case "/pic/cover/l/1.jpg":
			img := image.NewRGBA(image.Rect(0, 0, 900, 1270))
			for y := range 1270 {
				for x := range 900 {
					img.Set(x, y, color.RGBA{uint8(x), uint8(y), uint8(x ^ y), 255})
				}
			}
			_ = jpeg.Encode(w, img, nil)
		case "/v0/episodes":
			fmt.Fprint(w, `{"data":[{"id":1,"ep":1,"sort":1},{"id":2,"ep":2,"sort":2},{"id":3,"ep":3,"sort":3}],"total":3}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c := bangumi.New("test")
	c.BaseURL = srv.URL
	// Images come from Bangumi's image host; send those here too.
	c.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		r.URL.Scheme, r.URL.Host = "http", strings.TrimPrefix(srv.URL, "http://")
		return http.DefaultTransport.RoundTrip(r)
	})}
	return c
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", w.Body.String(), err)
	}
	return v
}

func inviteFriend(t *testing.T, h http.Handler, admin *client, username string, canWatch bool) *client {
	t.Helper()
	anime := "none"
	if canWatch {
		anime = "view"
	}
	w := admin.do("POST", "/api/admin/invites", map[string]any{
		"note":        "",
		"permissions": map[string]any{"anime": anime, "resources": "download", "r18": false, "canUpload": false, "uploadQuotaBytes": 0},
	})
	expect(t, w, http.StatusCreated)
	token := decode[struct{ Token string }](t, w).Token
	friend := &client{t: t, h: h, remote: public}
	expect(t, friend.do("POST", "/api/invites/"+token+"/accept", map[string]string{
		"username": username, "displayName": username, "password": pw,
	}), http.StatusOK)
	return friend
}

func TestImportAndWatch(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	src := t.TempDir()
	video := filepath.Join(src, "[Sub] Test - 01 [1080p].mp4")
	if err := os.WriteFile(video, []byte("0123456789abcdef"), 0o644); err != nil {
		t.Fatal(err)
	}

	w := admin.do("GET", "/api/admin/anime/search?q=test", nil)
	expect(t, w, http.StatusOK)
	if hits := decode[[]struct{ ID int64 }](t, w); len(hits) != 1 || hits[0].ID != 1 {
		t.Fatalf("search: %s", w.Body.String())
	}

	w = admin.do("POST", "/api/admin/anime/preview", map[string]any{"source": src, "subjectId": 1})
	expect(t, w, http.StatusOK)
	preview := decode[struct {
		Folder string
		Files  []struct {
			Source string
			Number float64
			Skip   bool
		}
	}](t, w)
	if preview.Folder != "測試 (2024)" || len(preview.Files) != 1 || preview.Files[0].Number != 1 {
		t.Fatalf("preview: %s", w.Body.String())
	}

	// Only the admin, and only from a trusted network, may import.
	friend := inviteFriend(t, h, admin, "ming", true)
	body := map[string]any{"subjectId": 1, "title": "測試", "source": src, "mode": "link",
		"items": []map[string]any{{"source": video, "number": 1}}}
	expect(t, friend.do("POST", "/api/admin/anime/import", body), http.StatusForbidden)
	w = admin.do("POST", "/api/admin/anime/import", body)
	expect(t, w, http.StatusAccepted)
	started := decode[struct{ WorkID, JobID int64 }](t, w)

	deadline := time.Now().Add(5 * time.Second)
	for {
		w = admin.do("GET", fmt.Sprintf("/api/admin/jobs/%d", started.JobID), nil)
		expect(t, w, http.StatusOK)
		if status := decode[struct{ Status string }](t, w).Status; status == "done" {
			break
		} else if status == "failed" || time.Now().After(deadline) {
			t.Fatalf("job: %s", w.Body.String())
		}
		time.Sleep(10 * time.Millisecond)
	}

	w = friend.do("GET", "/api/anime/home", nil)
	expect(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"key":"2024-04"`) {
		t.Fatalf("home: %s", w.Body.String())
	}
	w = friend.do("GET", fmt.Sprintf("/api/anime/works/%d", started.WorkID), nil)
	expect(t, w, http.StatusOK)
	work := decode[struct {
		Episodes []struct {
			ID        int64
			Available bool
		}
		Next *struct{ ID int64 }
	}](t, w)
	if len(work.Episodes) != 3 || !work.Episodes[0].Available || work.Next == nil || work.Next.ID != work.Episodes[0].ID {
		t.Fatalf("work: %s", w.Body.String())
	}
	ep := work.Episodes[0].ID

	// Browsers ask for byte ranges while seeking.
	friend.headers = map[string]string{"Range": "bytes=4-7"}
	w = friend.do("GET", fmt.Sprintf("/api/anime/episodes/%d/video", ep), nil)
	friend.headers = nil
	expect(t, w, http.StatusPartialContent)
	if w.Body.String() != "4567" || w.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("range: %q %s", w.Body.String(), w.Header().Get("Content-Type"))
	}
	expect(t, friend.do("GET", fmt.Sprintf("/api/anime/episodes/%d/video", work.Episodes[1].ID), nil), http.StatusNotFound)
	// Without ffmpeg an mp4 plays as it is.
	w = friend.do("GET", fmt.Sprintf("/api/anime/episodes/%d/playback", ep), nil)
	expect(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"mode":"direct"`) {
		t.Fatalf("playback: %s", w.Body.String())
	}
	expect(t, friend.do("GET", fmt.Sprintf("/api/anime/episodes/%d/hls/master.m3u8", ep), nil), http.StatusServiceUnavailable)

	expect(t, friend.do("PUT", fmt.Sprintf("/api/anime/episodes/%d/progress", ep),
		map[string]any{"position": 5, "duration": 1440}), http.StatusNoContent)
	// Someone watching holds back an update.
	if a := decode[struct{ Active int }](t, admin.do("GET", "/api/admin/update", nil)).Active; a != 1 {
		t.Fatalf("active after saving progress = %d, want 1", a)
	}
	w = friend.do("GET", "/api/anime/home", nil)
	if !strings.Contains(w.Body.String(), `"position":5`) {
		t.Fatalf("continue watching: %s", w.Body.String())
	}
	// Progress is per user.
	w = admin.do("GET", "/api/anime/home", nil)
	if !strings.Contains(w.Body.String(), `"continue":[]`) {
		t.Fatalf("admin continue watching: %s", w.Body.String())
	}
	type history struct {
		Items []struct {
			Episode  struct{ ID int64 }
			Position float64
		}
	}
	if h := decode[history](t, friend.do("GET", "/api/anime/history", nil)); len(h.Items) != 1 ||
		h.Items[0].Episode.ID != ep || h.Items[0].Position != 5 {
		t.Fatalf("history: %+v", h)
	}
	if h := decode[history](t, admin.do("GET", "/api/anime/history", nil)); len(h.Items) != 0 {
		t.Fatalf("admin history: %+v", h)
	}

	// A friend without anime access sees none of it.
	other := inviteFriend(t, h, admin, "hua", false)
	expect(t, other.do("GET", "/api/anime/home", nil), http.StatusForbidden)
	expect(t, other.do("GET", "/api/anime/history", nil), http.StatusForbidden)
	expect(t, other.do("GET", fmt.Sprintf("/api/anime/episodes/%d/video", ep), nil), http.StatusForbidden)
	expect(t, (&client{t: t, h: h, remote: public}).do("GET", "/api/anime/home", nil), http.StatusUnauthorized)
}

func TestImportErrorsAreReadable(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	w := admin.do("POST", "/api/admin/anime/preview", map[string]any{"source": "not/absolute", "subjectId": 1})
	expect(t, w, http.StatusUnprocessableEntity)
	if !strings.Contains(w.Body.String(), `"code":"anime_source_not_absolute"`) {
		t.Fatalf("body: %s", w.Body.String())
	}
	w = admin.do("POST", "/api/admin/anime/preview", map[string]any{"source": t.TempDir(), "subjectId": 1})
	expect(t, w, http.StatusUnprocessableEntity)
	expect(t, admin.do("POST", "/api/admin/anime/preview", map[string]any{"source": t.TempDir(), "subjectId": 99}),
		http.StatusUnprocessableEntity) // no videos is checked before Bangumi
	expect(t, admin.do("GET", "/api/admin/jobs/99", nil), http.StatusNotFound)
}
