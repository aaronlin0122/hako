package app

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeVolume writes a CBZ of pages pages, each width wide.
func writeVolume(t *testing.T, path string, pages, width int) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for i := range pages {
		w, _ := zw.Create(fmt.Sprintf("%03d.jpg", i+1))
		_ = jpeg.Encode(w, image.NewGray(image.Rect(0, 0, width, 300)), nil)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestMangaImportReadDownload(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	src := t.TempDir()
	v1, v2 := filepath.Join(src, "测试漫画 第01卷.cbz"), filepath.Join(src, "测试漫画 第02卷.cbz")
	writeVolume(t, v1, 3, 200)
	writeVolume(t, v2, 2, 201)
	os.WriteFile(filepath.Join(src, "readme.txt"), []byte("not a volume"), 0o644)

	w := admin.do("GET", "/api/admin/manga/search?q=test", nil)
	expect(t, w, http.StatusOK)
	if hits := decode[[]struct{ ID int64 }](t, w); len(hits) != 1 || hits[0].ID != 2 {
		t.Fatalf("search: %s", w.Body.String())
	}
	w = admin.do("POST", "/api/admin/manga/preview", map[string]any{"source": src, "subjectId": 2})
	expect(t, w, http.StatusOK)
	preview := decode[struct {
		Title, Folder string
		Authors       []string
		Volumes       []struct {
			Source string
			Number float64
			Format string
			Skip   bool
		}
	}](t, w)
	if preview.Title != "測試漫畫" || preview.Folder != "漫畫/測試漫畫 (2020)" || len(preview.Volumes) != 2 ||
		preview.Volumes[0].Number != 1 || preview.Volumes[1].Number != 2 || preview.Volumes[0].Format != "zip" ||
		len(preview.Authors) != 1 {
		t.Fatalf("preview: %s", w.Body.String())
	}

	friend := inviteFriend(t, h, admin, "ming", false)
	body := map[string]any{"subjectId": 2, "title": "", "source": src, "mode": "copy",
		"items": []map[string]any{{"source": v1, "number": 1}, {"source": v2, "number": 2}}}
	expect(t, friend.do("POST", "/api/admin/manga/import", body), http.StatusForbidden)
	w = admin.do("POST", "/api/admin/manga/import", body)
	expect(t, w, http.StatusAccepted)
	started := decode[struct{ MangaID, JobID int64 }](t, w)
	waitJob(t, admin, started.JobID)
	waitIdle(t, admin)

	series := fmt.Sprintf("/api/manga/series/%d", started.MangaID)
	type detail struct {
		Title       string
		HasCover    bool
		CanDownload bool
		Volumes     []struct {
			ID     int64
			Number float64
			Pages  int
			View   string
		}
		Next *struct {
			Volume struct{ ID int64 }
			Page   int
		}
	}
	d := decode[detail](t, admin.do("GET", series, nil))
	if d.Title != "測試漫畫" || !d.HasCover || len(d.Volumes) != 2 || d.Volumes[0].Pages != 3 ||
		d.Volumes[1].View != "ready" || d.Next == nil || d.Next.Volume.ID != d.Volumes[0].ID {
		t.Fatalf("series: %+v", d)
	}
	expect(t, admin.do("GET", series+"/cover", nil), http.StatusOK)

	// A friend made before manga existed may read it; this one was invited
	// with none.
	expect(t, friend.do("GET", "/api/manga/home", nil), http.StatusForbidden)
	setPermissions(t, admin, "ming", map[string]any{"anime": "none", "resources": "none", "manga": "view",
		"r18": false, "canUpload": false, "uploadQuotaBytes": 0})

	vol := fmt.Sprintf("/api/manga/volumes/%d", d.Volumes[0].ID)
	w = friend.do("GET", vol, nil)
	expect(t, w, http.StatusOK)
	reader := decode[struct {
		Pages []struct{ W, H int }
		Next  *struct{ ID int64 }
	}](t, w)
	if len(reader.Pages) != 3 || reader.Pages[0].W != 200 || reader.Next == nil || reader.Next.ID != d.Volumes[1].ID {
		t.Fatalf("volume: %s", w.Body.String())
	}
	w = friend.do("GET", vol+"/pages/2", nil)
	expect(t, w, http.StatusOK)
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(w.Body.Bytes())); err != nil || cfg.Width != 200 {
		t.Fatalf("page: %v %v", cfg, err)
	}
	expect(t, friend.do("GET", vol+"/pages/3", nil), http.StatusNotFound)

	// Reading to the last page finishes the volume; the next is where to go on.
	expect(t, friend.do("PUT", vol+"/progress", map[string]any{"page": 2}), http.StatusNoContent)
	home := decode[struct {
		Continue []struct {
			Volume struct{ ID int64 }
			Page   int
		}
		Series []struct{ Read int }
	}](t, friend.do("GET", "/api/manga/home", nil))
	if len(home.Continue) != 1 || home.Continue[0].Volume.ID != d.Volumes[1].ID || len(home.Series) != 1 || home.Series[0].Read != 1 {
		t.Fatalf("home: %+v", home)
	}

	// Only those who may download get the files.
	for _, path := range []string{vol + "/download", series + "/zip"} {
		w = friend.do("GET", path, nil)
		expect(t, w, http.StatusForbidden)
		if !strings.Contains(w.Body.String(), `"code":"cannot_download"`) {
			t.Fatalf("%s: %s", path, w.Body.String())
		}
	}
	w = admin.do("GET", vol+"/download", nil)
	expect(t, w, http.StatusOK)
	if orig, _ := os.ReadFile(v1); !bytes.Equal(w.Body.Bytes(), orig) {
		t.Fatal("the download is not the volume's file")
	}
	w = admin.do("GET", series+"/zip", nil)
	expect(t, w, http.StatusOK)
	if zr, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len())); err != nil || len(zr.File) != 2 {
		t.Fatalf("zip: %v", err)
	}

	// A share link opens the series to anyone, its files only if it says so.
	shares := fmt.Sprintf("/api/admin/manga/%d/shares", started.MangaID)
	expect(t, friend.do("POST", shares, map[string]any{"expires": "7d"}), http.StatusForbidden)
	w = admin.do("POST", shares, map[string]any{"expires": "7d"})
	expect(t, w, http.StatusCreated)
	readOnly := "/api/s/" + decode[struct{ Token string }](t, w).Token
	w = admin.do("POST", shares, map[string]any{"expires": "never", "canDownload": true})
	expect(t, w, http.StatusCreated)
	full := "/api/s/" + decode[struct{ Token string }](t, w).Token
	guest := &client{t: t, h: h, remote: public}
	opened := decode[struct {
		Resource *struct{}
		Manga    *struct {
			Title       string
			CanDownload bool
			Volumes     []struct{ Page int }
		}
	}](t, guest.do("GET", readOnly, nil))
	if opened.Resource != nil || opened.Manga == nil || opened.Manga.Title != "測試漫畫" || opened.Manga.CanDownload ||
		len(opened.Manga.Volumes) != 2 {
		t.Fatalf("share: %+v", opened)
	}
	shared := fmt.Sprintf("%s/manga/volumes/%d", readOnly, d.Volumes[0].ID)
	expect(t, guest.do("GET", shared, nil), http.StatusOK)
	expect(t, guest.do("GET", shared+"/pages/1", nil), http.StatusOK)
	expect(t, guest.do("GET", readOnly+"/cover", nil), http.StatusOK)
	expect(t, guest.do("GET", shared+"/download", nil), http.StatusForbidden)
	expect(t, guest.do("GET", readOnly+"/manga/zip", nil), http.StatusForbidden)
	expect(t, guest.do("GET", readOnly+"/zip", nil), http.StatusNotFound)
	w = guest.do("GET", fmt.Sprintf("%s/manga/volumes/%d/download", full, d.Volumes[0].ID), nil)
	expect(t, w, http.StatusOK)
	if orig, _ := os.ReadFile(v1); !bytes.Equal(w.Body.Bytes(), orig) {
		t.Fatal("the shared download is not the volume's file")
	}
	expect(t, guest.do("GET", full+"/manga/zip", nil), http.StatusOK)
	// Public, a series reads online for anyone with the address; saving its
	// files is the admin's choice, changed without changing the address.
	publicURL := fmt.Sprintf("/api/admin/manga/%d/public", started.MangaID)
	type publicLink struct {
		Public      bool
		Token       string
		CanDownload bool
	}
	expect(t, friend.do("PUT", publicURL, map[string]bool{"public": true}), http.StatusForbidden)
	pub := decode[publicLink](t, admin.do("PUT", publicURL, map[string]bool{"public": true}))
	if !pub.Public || pub.Token == "" || pub.CanDownload {
		t.Fatalf("public: %+v", pub)
	}
	pubVolume := fmt.Sprintf("/api/s/%s/manga/volumes/%d", pub.Token, d.Volumes[0].ID)
	expect(t, guest.do("GET", pubVolume+"/pages/1", nil), http.StatusOK)
	expect(t, guest.do("GET", pubVolume+"/download", nil), http.StatusForbidden)
	if again := decode[publicLink](t, admin.do("PUT", publicURL, map[string]bool{"public": true, "canDownload": true})); again.Token != pub.Token || !again.CanDownload {
		t.Fatalf("download allowed: %+v", again)
	}
	expect(t, guest.do("GET", pubVolume+"/download", nil), http.StatusOK)
	if off := decode[publicLink](t, admin.do("PUT", publicURL, map[string]bool{"public": false})); off.Public {
		t.Fatalf("private: %+v", off)
	}
	expect(t, guest.do("GET", pubVolume+"/pages/1", nil), http.StatusNotFound)
	links := decode[[]struct {
		ID          int64
		CanDownload bool
		Downloads   *int
	}](t, admin.do("GET", shares, nil))
	if len(links) != 2 || links[0].CanDownload != true || links[0].Downloads == nil || *links[0].Downloads != 2 {
		t.Fatalf("links: %+v", links)
	}
	// Changed, a link keeps its address: the read-only one now saves files too.
	edit := fmt.Sprintf("/api/shares/%d", links[1].ID)
	expect(t, friend.do("PATCH", edit, map[string]any{"canDownload": true}), http.StatusNotFound)
	// Away from home, even the admin cannot see or change a work's link.
	away := &client{t: t, h: h, remote: public, cookie: admin.cookie}
	expect(t, away.do("PATCH", edit, map[string]any{"password": "seen-from-afar"}), http.StatusNotFound)
	expect(t, away.do("DELETE", edit, nil), http.StatusNotFound)
	expect(t, admin.do("PATCH", edit, map[string]any{"canDownload": true, "expires": "1d"}), http.StatusNoContent)
	expect(t, guest.do("GET", shared+"/download", nil), http.StatusOK)
	expect(t, admin.do("PATCH", edit, map[string]any{"password": "abc"}), http.StatusUnprocessableEntity)
	all := decode[[]struct {
		Kind     string
		TargetID int64
		Title    string
	}](t, admin.do("GET", "/api/admin/shares", nil))
	if len(all) != 2 || all[0].Kind != "manga" || all[0].TargetID != started.MangaID || all[0].Title != "測試漫畫" {
		t.Fatalf("all links: %+v", all)
	}

	// Marked R18, the series is gone for the friend, as if it never was.
	expect(t, admin.do("PUT", fmt.Sprintf("/api/admin/manga/%d", started.MangaID), map[string]any{
		"title": "測試漫畫", "summary": "", "authors": "某人", "r18": true}), http.StatusNoContent)
	for _, path := range []string{series, vol, vol + "/pages/0"} {
		expect(t, friend.do("GET", path, nil), http.StatusNotFound)
	}
	if home := decode[struct{ Series []any }](t, friend.do("GET", "/api/manga/home", nil)); len(home.Series) != 0 {
		t.Fatalf("home shows an R18 series: %+v", home)
	}
	if found := decode[struct{ Manga []any }](t, friend.do("GET", "/api/search?q=測試", nil)); len(found.Manga) != 0 {
		t.Fatal("search finds an R18 series")
	}
	if found := decode[struct{ Manga []any }](t, admin.do("GET", "/api/search?q=测试", nil)); len(found.Manga) != 1 {
		t.Fatal("search does not find the series")
	}

	// Taken out with its files, which go to the trash.
	expect(t, admin.do("DELETE", fmt.Sprintf("/api/admin/manga/%d?deleteFiles=true", started.MangaID), nil), http.StatusNoContent)
	expect(t, admin.do("GET", series, nil), http.StatusNotFound)
	expect(t, guest.do("GET", full, nil), http.StatusNotFound)
}

// setPermissions changes what the friend called username may do.
func setPermissions(t *testing.T, admin *client, username string, p map[string]any) {
	t.Helper()
	users := decode[[]struct {
		ID       int64
		Username string
	}](t, admin.do("GET", "/api/admin/users", nil))
	for _, u := range users {
		if u.Username == username {
			expect(t, admin.do("PUT", fmt.Sprintf("/api/admin/users/%d/roles", u.ID), map[string]any{"roles": roleOf(t, admin, p)}), http.StatusOK)
			return
		}
	}
	t.Fatalf("no user %s", username)
}

// waitIdle waits until no job is queued or running.
func waitIdle(t *testing.T, c *client) {
	t.Helper()
	for range 3000 {
		jobs := decode[struct {
			Jobs []struct{ Status string }
		}](t, c.do("GET", "/api/admin/jobs", nil))
		busy := false
		for _, j := range jobs.Jobs {
			busy = busy || j.Status == "queued" || j.Status == "running"
		}
		if !busy {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("jobs still running")
}

// A friend sends manga as an upload; the admin imports it from there into
// the manga library, which takes the upload away.
func TestMangaUpload(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	friend := inviteFriend(t, h, admin, "rin", false)
	fields := map[string]any{"title": "测试漫画", "category": "software", "description": "", "note": "第 3 卷",
		"r18": false, "manga": true}
	expect(t, friend.do("POST", "/api/resources", fields), http.StatusForbidden)
	setPermissions(t, admin, "rin", map[string]any{"anime": "none", "resources": "none", "manga": "view",
		"r18": false, "canUpload": true, "uploadQuotaBytes": 10 << 20})

	w := friend.do("POST", "/api/resources", fields)
	expect(t, w, http.StatusCreated)
	created := decode[struct {
		ID       int64
		Manga    bool
		Category string
	}](t, w)
	if !created.Manga || created.Category != "book" {
		t.Fatalf("created: %+v", created)
	}
	base := fmt.Sprintf("/api/resources/%d", created.ID)
	vol := filepath.Join(t.TempDir(), "v.cbz")
	writeVolume(t, vol, 2, 200)
	data, _ := os.ReadFile(vol)
	w = friend.do("POST", base+"/uploads", map[string]any{"name": "测试漫画 第03卷.cbz", "size": len(data)})
	expect(t, w, http.StatusOK)
	up := decode[struct{ ID int64 }](t, w).ID
	expect(t, friend.do("PUT", fmt.Sprintf("%s/uploads/%d?offset=0", base, up), rawBody(data)), http.StatusOK)
	expect(t, friend.do("POST", base+"/submit", nil), http.StatusOK)

	// It is not published: the admin imports it.
	w = admin.do("POST", fmt.Sprintf("/api/admin/reviews/%d/approve", created.ID), nil)
	expect(t, w, http.StatusConflict)
	if !strings.Contains(w.Body.String(), `"code":"manga_upload"`) {
		t.Fatalf("approve: %s", w.Body.String())
	}
	// It waits in the friend's folder, and becomes a series there.
	reviews := decode[struct {
		Pending []struct {
			ID          int64
			Manga       bool
			MangaSource string
			MangaHere   string
		}
	}](t, admin.do("GET", "/api/admin/reviews", nil))
	if len(reviews.Pending) != 1 || !reviews.Pending[0].Manga || reviews.Pending[0].MangaSource != "" ||
		reviews.Pending[0].MangaHere != "好友/rin/测试漫画" {
		t.Fatalf("reviews: %+v", reviews)
	}
	here := reviews.Pending[0].MangaHere
	w = admin.do("POST", "/api/admin/manga/preview", map[string]any{"here": here, "subjectId": 2})
	expect(t, w, http.StatusOK)
	preview := decode[struct {
		Volumes []struct {
			Source string
			Number float64
		}
	}](t, w)
	if len(preview.Volumes) != 1 || preview.Volumes[0].Number != 3 {
		t.Fatalf("preview: %s", w.Body.String())
	}
	// The friend marked it R18; a new series takes the mark.
	body := map[string]any{"subjectId": 2, "title": "", "here": here, "mode": "move", "r18": true,
		"items": []map[string]any{{"source": preview.Volumes[0].Source, "number": 3}}}
	w = admin.do("POST", "/api/admin/manga/import", body)
	expect(t, w, http.StatusAccepted)
	started := decode[struct{ MangaID, JobID int64 }](t, w)
	waitJob(t, admin, started.JobID)
	waitIdle(t, admin)

	d := decode[struct {
		R18     bool
		Volumes []struct {
			Number float64
			View   string
		}
	}](t, admin.do("GET", fmt.Sprintf("/api/manga/series/%d", started.MangaID), nil))
	if !d.R18 || len(d.Volumes) != 1 || d.Volumes[0].Number != 3 || d.Volumes[0].View != "ready" {
		t.Fatalf("series: %+v", d)
	}
	// The upload is done with; its file stays, the series'.
	expect(t, friend.do("GET", base, nil), http.StatusNotFound)
	l := decode[struct{ Entries []struct{ Name, Tag string } }](t, admin.do("GET", "/api/files?path="+urlPath(here), nil))
	if len(l.Entries) != 1 || l.Entries[0].Name != "测试漫画 第03卷.cbz" {
		t.Fatalf("the upload's folder: %+v", l)
	}
	if r := decode[struct{ Pending []any }](t, admin.do("GET", "/api/admin/reviews", nil)); len(r.Pending) != 0 {
		t.Fatalf("still waiting: %+v", r)
	}
}
