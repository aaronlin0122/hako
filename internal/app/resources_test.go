package app

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/api"
	"github.com/aaronlin0122/hako/web"
)

func TestResourceUploadReviewShare(t *testing.T) {
	deps := newDeps(t, nil)
	h := Handler(deps)
	preview := func(path string) *web.Preview {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "hako.example.com"
		return api.Previews(deps)(r)
	}
	admin := setupAdmin(t, h)
	friend := inviteFriend(t, h, admin, "mei", false)
	viewer := inviteFriend(t, h, admin, "ken", false)

	// Friends upload only with permission.
	fields := map[string]any{"title": "好書", "category": "book", "description": "說明", "note": "請收", "r18": false}
	expect(t, friend.do("POST", "/api/resources", fields), http.StatusForbidden)
	users := decode[[]struct {
		ID       int64
		Username string
	}](t, admin.do("GET", "/api/admin/users", nil))
	var meiID int64
	for _, u := range users {
		if u.Username == "mei" {
			meiID = u.ID
		}
	}
	admin.remote = local
	expect(t, admin.do("PUT", fmt.Sprintf("/api/admin/users/%d/roles", meiID), map[string]any{"roles": roleOf(t, admin, map[string]any{
		"anime": "none", "resources": "download", "manga": "none", "r18": false, "canUpload": true, "uploadQuotaBytes": 1 << 20,
	})}), http.StatusOK)

	w := friend.do("POST", "/api/resources", fields)
	expect(t, w, http.StatusCreated)
	id := decode[struct{ ID int64 }](t, w).ID
	base := fmt.Sprintf("/api/resources/%d", id)
	type upload struct {
		ID       int64
		Received int64
		File     *struct{ ID int64 }
	}
	start := func(name string, size int) upload {
		w := friend.do("POST", base+"/uploads", map[string]any{"name": name, "size": size})
		expect(t, w, http.StatusOK)
		return decode[upload](t, w)
	}
	// One file in two pieces, with a misplaced piece in between.
	up := start("卷一/第1章.txt", 11)
	piece := func(offset int, body string) *httptest.ResponseRecorder {
		return friend.do("PUT", fmt.Sprintf("%s/uploads/%d?offset=%d", base, up.ID, offset), rawBody(body))
	}
	expect(t, piece(0, "hello"), http.StatusOK)
	expect(t, piece(0, "hello"), http.StatusConflict)
	expect(t, viewer.do("GET", fmt.Sprintf("%s/uploads/%d", base, up.ID), nil), http.StatusNotFound)
	if got := start("卷一/第1章.txt", 11); got.ID != up.ID || got.Received != 5 {
		t.Fatalf("resume: %+v", got)
	}
	w = piece(5, " world")
	expect(t, w, http.StatusOK)
	if decode[upload](t, w).File == nil {
		t.Fatal("finished upload has no file")
	}
	up = start("b.txt", 6)
	expect(t, piece(0, "second"), http.StatusOK)
	up = start("畫/01.png", 8)
	expect(t, piece(0, "\x89PNG\r\n\x1a\n"), http.StatusOK)
	expect(t, friend.do("POST", base+"/uploads", map[string]any{"name": "../x", "size": 1}), http.StatusUnprocessableEntity)
	up = start("gone.txt", 3)
	expect(t, friend.do("DELETE", fmt.Sprintf("%s/uploads/%d", base, up.ID), nil), http.StatusNoContent)
	expect(t, piece(0, "abc"), http.StatusNotFound)
	expect(t, viewer.do("GET", base, nil), http.StatusNotFound)
	expect(t, friend.do("POST", base+"/submit", nil), http.StatusOK)

	w = admin.do("GET", "/api/admin/reviews", nil)
	expect(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"title":"好書"`) {
		t.Fatalf("reviews: %s", w.Body.String())
	}
	expect(t, admin.do("POST", fmt.Sprintf("/api/admin/reviews/%d/approve", id), nil), http.StatusNoContent)
	// The uploader's note to the admin is for the two of them.
	type noted struct{ Note string }
	if got := decode[noted](t, viewer.do("GET", fmt.Sprintf("/api/resources/%d", id), nil)); got.Note != "" {
		t.Fatalf("another friend reads the note: %q", got.Note)
	}
	if got := decode[noted](t, friend.do("GET", fmt.Sprintf("/api/resources/%d", id), nil)); got.Note != "請收" {
		t.Fatalf("the uploader's own note: %q", got.Note)
	}
	if got := decode[struct{ Resources []noted }](t, viewer.do("GET", "/api/resources", nil)); len(got.Resources) == 0 || got.Resources[0].Note != "" {
		t.Fatalf("the note in the list: %+v", got)
	}

	detail := decode[struct {
		Status   string
		CanShare bool
		Files    []struct {
			ID      int64
			Name    string
			Preview string
		}
	}](t, viewer.do("GET", base, nil))
	if detail.Status != "published" || detail.CanShare || len(detail.Files) != 3 || detail.Files[1].Preview != "text" || detail.Files[2].Preview != "image" {
		t.Fatalf("viewer detail: %+v", detail)
	}
	fileURL := fmt.Sprintf("%s/files/%d", base, detail.Files[1].ID) // b.txt, 卷一/第1章.txt, 畫/01.png
	viewer.headers = map[string]string{"Range": "bytes=6-"}
	w = viewer.do("GET", fileURL, nil)
	viewer.headers = nil
	expect(t, w, http.StatusPartialContent)
	if w.Body.String() != "world" || !strings.Contains(w.Header().Get("Content-Disposition"), "filename*=UTF-8''%E7%AC%AC1%E7%AB%A0.txt") {
		t.Fatalf("range download: %q %q", w.Body.String(), w.Header().Get("Content-Disposition"))
	}

	w = viewer.do("GET", base+"/zip", nil)
	expect(t, w, http.StatusOK)
	zr, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil || len(zr.File) != 3 || zr.File[1].Name != "卷一/第1章.txt" {
		t.Fatalf("zip: %v %+v", err, zr)
	}
	// A picture or text shows in the page, uncounted; anything else is still saved.
	w = viewer.do("GET", fmt.Sprintf("%s/files/%d?view=page", base, detail.Files[2].ID), nil)
	expect(t, w, http.StatusOK)
	if w.Header().Get("Content-Type") != "image/png" || w.Header().Get("Content-Disposition") != "" {
		t.Fatalf("view picture: %q %q", w.Header().Get("Content-Type"), w.Header().Get("Content-Disposition"))
	}
	w = viewer.do("GET", fileURL+"?view=page", nil)
	if w.Header().Get("Content-Type") != "text/plain" || w.Body.String() != "hello world" {
		t.Fatalf("view text: %q %q", w.Header().Get("Content-Type"), w.Body.String())
	}
	// The grid's thumbnail: a picture Go cannot read comes as it is; text has none.
	w = viewer.do("GET", fmt.Sprintf("%s/files/%d?view=thumb", base, detail.Files[2].ID), nil)
	expect(t, w, http.StatusOK)
	if w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("thumbnail: %q", w.Header().Get("Content-Type"))
	}
	expect(t, viewer.do("GET", fileURL+"?view=thumb", nil), http.StatusNotFound)
	// Read in Traditional characters, as UTF-8, uncounted too.
	w = viewer.do("GET", fileURL+"?view=traditional&charset=gbk", nil)
	if w.Header().Get("Content-Type") != "text/plain; charset=utf-8" || w.Body.String() != "hello world" {
		t.Fatalf("view traditional: %q %q", w.Header().Get("Content-Type"), w.Body.String())
	}
	expect(t, viewer.do("GET", fileURL+"?view=traditional&charset=latin1", nil), http.StatusUnprocessableEntity)
	// In parts, as UTF-8; past the end, nothing.
	if w = viewer.do("GET", fileURL+"?view=text&charset=utf-8&part=0", nil); w.Body.String() != "hello world" {
		t.Fatalf("text part 0: %q", w.Body.String())
	}
	if w = viewer.do("GET", fileURL+"?view=text&part=1", nil); w.Code != http.StatusOK || w.Body.Len() != 0 {
		t.Fatalf("text part 1: %d %q", w.Code, w.Body.String())
	}
	expect(t, viewer.do("GET", fileURL+"?view=text&part=64", nil), http.StatusUnprocessableEntity)
	// The resumed range and what was shown did not count; the ZIP did.
	if got := decode[struct{ Downloads int }](t, viewer.do("GET", base, nil)).Downloads; got != 1 {
		t.Fatalf("downloads = %d, want 1", got)
	}

	// Share with a password; the link needs no account.
	expect(t, viewer.do("POST", base+"/shares", map[string]any{"expires": "7d"}), http.StatusForbidden)
	w = friend.do("POST", base+"/shares", map[string]any{"expires": "7d", "password": "芝麻開門"})
	expect(t, w, http.StatusCreated)
	share := decode[struct {
		Token string
		Link  struct{ ID int64 }
	}](t, w)
	// A chat app shows nothing of a link behind a password.
	if p := preview("/s/" + share.Token); p == nil || p.Title != "" || p.Image != "" || p.URL != "http://hako.example.com/s/"+share.Token {
		t.Fatalf("locked preview: %+v", p)
	}
	if preview("/resources") != nil {
		t.Fatal("preview for a page that is not a share link")
	}
	stranger := &client{t: t, h: h, remote: public}
	w = stranger.do("GET", "/api/s/"+share.Token, nil)
	expect(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"locked":true`) || strings.Contains(w.Body.String(), "好書") {
		t.Fatalf("locked share: %s", w.Body.String())
	}
	expect(t, stranger.do("GET", "/api/s/"+share.Token+"/zip", nil), http.StatusForbidden)
	expect(t, stranger.do("POST", "/api/s/"+share.Token+"/unlock", map[string]string{"password": "錯"}), http.StatusForbidden)
	w = stranger.do("POST", "/api/s/"+share.Token+"/unlock", map[string]string{"password": "芝麻開門"})
	expect(t, w, http.StatusNoContent)
	ck := w.Result().Cookies()[0]
	if ck.Path != "/api/s/"+share.Token || !ck.HttpOnly || ck.MaxAge != 30*24*60*60 {
		t.Fatalf("share cookie: %+v", ck)
	}
	stranger.headers = map[string]string{"Cookie": ck.Name + "=" + ck.Value}
	w = stranger.do("GET", "/api/s/"+share.Token, nil)
	expect(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"title":"好書"`) {
		t.Fatalf("unlocked share: %s", w.Body.String())
	}
	w = stranger.do("GET", fmt.Sprintf("/api/s/%s/files/%d", share.Token, detail.Files[0].ID), nil)
	expect(t, w, http.StatusOK)
	if b, _ := io.ReadAll(w.Body); string(b) != "second" {
		t.Fatalf("shared file: %q", b)
	}
	// Only files of the shared resource.
	expect(t, stranger.do("GET", fmt.Sprintf("/api/s/%s/files/%d", share.Token, 999), nil), http.StatusNotFound)
	// The download counts for the link; looking at the file in the page does not.
	expect(t, stranger.do("GET", fmt.Sprintf("/api/s/%s/files/%d?view=page", share.Token, detail.Files[0].ID), nil), http.StatusOK)
	// The same address saving it again soon is the same download.
	sharedFile := fmt.Sprintf("/api/s/%s/files/%d", share.Token, detail.Files[0].ID)
	expect(t, stranger.do("GET", sharedFile, nil), http.StatusOK)
	// What is sent decides, not how the range was written: a suffix range
	// longer than the file is the whole file; a resumed download, a
	// one-byte probe and a HEAD are not downloads.
	other := &client{t: t, h: h, remote: "198.51.100.7:50000", headers: map[string]string{"Cookie": ck.Name + "=" + ck.Value}}
	for rng, want := range map[string]int{"bytes=-99999999": http.StatusPartialContent, "bytes=3-": http.StatusPartialContent,
		"bytes=0-0": http.StatusPartialContent} {
		other.headers["Range"] = rng
		expect(t, other.do("GET", sharedFile, nil), want)
	}
	delete(other.headers, "Range")
	expect(t, other.do("HEAD", sharedFile, nil), http.StatusOK)
	links := decode[[]struct {
		Downloads      *int
		LastDownloadAt *time.Time
	}](t, friend.do("GET", base+"/shares", nil))
	if len(links) != 1 || links[0].Downloads == nil || *links[0].Downloads != 2 || links[0].LastDownloadAt == nil {
		t.Fatalf("link downloads: %+v", links)
	}
	// Who manages the link sees what was saved through it; only the admin at
	// home sees from which address.
	type download struct {
		Zip     bool
		Subject string
		IP      string
	}
	logURL := fmt.Sprintf("/api/shares/%d/downloads", share.Link.ID)
	if got := decode[[]download](t, friend.do("GET", logURL, nil)); len(got) != 2 || got[0].Zip ||
		!strings.HasSuffix(got[0].Subject, " / "+detail.Files[0].Name) || got[0].IP != "" {
		t.Fatalf("downloads for the friend: %+v", got)
	}
	if got := decode[[]download](t, admin.do("GET", logURL, nil)); len(got) != 2 || got[0].IP == "" {
		t.Fatalf("downloads for the admin: %+v", got)
	}
	expect(t, viewer.do("GET", logURL, nil), http.StatusNotFound)

	expect(t, viewer.do("DELETE", fmt.Sprintf("/api/shares/%d", share.Link.ID), nil), http.StatusNotFound)
	// The admin stops other people's links only from where admin pages open.
	away := *admin
	away.remote = public
	expect(t, away.do("DELETE", fmt.Sprintf("/api/shares/%d", share.Link.ID), nil), http.StatusNotFound)
	revocable := func(c *client) bool {
		l := decode[[]struct{ Revocable bool }](t, c.do("GET", base+"/shares", nil))
		return len(l) == 1 && l[0].Revocable
	}
	if !revocable(friend) || !revocable(admin) {
		t.Fatal("links said not revocable to who may stop them")
	}
	// Away, the admin has no say over what friends made: their links, their
	// files, their pages.
	expect(t, away.do("GET", base+"/shares", nil), http.StatusForbidden)
	expect(t, away.do("PUT", base, map[string]any{"title": "改掉", "category": "other", "description": "", "note": "", "r18": false}), http.StatusForbidden)
	expect(t, away.do("DELETE", base, nil), http.StatusForbidden)
	if d := decode[struct{ CanEdit, CanShare bool }](t, away.do("GET", base, nil)); d.CanEdit || d.CanShare {
		t.Fatalf("away, the admin may change a friend's resource: %+v", d)
	}
	// The admin sees what each friend's uploads take of their quota.
	for _, u := range decode[[]struct {
		Username      string
		UploadedBytes int64
	}](t, admin.do("GET", "/api/admin/users", nil)) {
		if u.Username == "mei" && u.UploadedBytes == 0 {
			t.Fatal("mei's uploads not counted")
		}
	}
	// The uploader stops a link the admin made to their resource.
	w = admin.do("POST", base+"/shares", map[string]any{"expires": "7d"})
	expect(t, w, http.StatusCreated)
	made := decode[struct {
		Token string
		Link  struct{ ID int64 }
	}](t, w)
	adminLink := made.Link.ID
	// Without a password, a chat app shows what it opens.
	if p := preview("/s/" + made.Token + "/anything"); p == nil || p.Title != "好書" || p.Description != "說明" {
		t.Fatalf("open preview: %+v", p)
	}
	// Who made the link, beside who uploaded it.
	opened := decode[struct {
		SharedBy string
		Resource struct{ CreatorName string }
	}](t, stranger.do("GET", "/api/s/"+made.Token, nil))
	if opened.SharedBy != "Aaron" || opened.Resource.CreatorName == "Aaron" {
		t.Fatalf("shared by: %+v", opened)
	}
	expect(t, viewer.do("DELETE", fmt.Sprintf("/api/shares/%d", adminLink), nil), http.StatusNotFound)
	expect(t, friend.do("DELETE", fmt.Sprintf("/api/shares/%d", adminLink), nil), http.StatusNoContent)
	expect(t, friend.do("DELETE", fmt.Sprintf("/api/shares/%d", share.Link.ID), nil), http.StatusNoContent)
	w = stranger.do("GET", "/api/s/"+share.Token, nil)
	expect(t, w, http.StatusNotFound)
	if !strings.Contains(w.Body.String(), `"code":"share_invalid"`) {
		t.Fatalf("revoked share: %s", w.Body.String())
	}
	expect(t, stranger.do("GET", "/api/s/nonsense", nil), http.StatusNotFound)

	// Only the admin makes a resource public: it gets one lasting link.
	if w = friend.do("PUT", base+"/public", map[string]bool{"public": true}); w.Code == http.StatusOK {
		t.Fatal("a friend made a resource public")
	}
	type publicState struct {
		Public      bool
		PublicToken string
	}
	pub := decode[publicState](t, admin.do("PUT", base+"/public", map[string]bool{"public": true}))
	if !pub.Public || pub.PublicToken == "" {
		t.Fatalf("made public: %+v", pub)
	}
	if again := decode[publicState](t, admin.do("PUT", base+"/public", map[string]bool{"public": true})); again.PublicToken != pub.PublicToken {
		t.Fatal("making it public again changed its link")
	}
	if seen := decode[publicState](t, friend.do("GET", base, nil)); !seen.Public || seen.PublicToken != "" {
		t.Fatalf("friend sees: %+v", seen)
	}
	// Nor does its uploader make it private again by stopping that link.
	for _, l := range decode[[]struct {
		ID     int64
		Public bool
	}](t, admin.do("GET", base+"/shares", nil)) {
		if l.Public {
			expect(t, friend.do("DELETE", fmt.Sprintf("/api/shares/%d", l.ID), nil), http.StatusNotFound)
		}
	}
	if seen := decode[publicState](t, friend.do("GET", base, nil)); !seen.Public {
		t.Fatal("the uploader made it private")
	}
	expect(t, (&client{t: t, h: h, remote: public}).do("GET", "/api/s/"+pub.PublicToken, nil), http.StatusOK)
	listed := decode[[]struct{ Public bool }](t, admin.do("GET", "/api/admin/shares", nil))
	if len(listed) != 1 || !listed[0].Public {
		t.Fatalf("listed: %+v", listed)
	}
	// Marked R18, it stays public; its visitors are asked their age.
	r18 := map[string]any{"title": "好書", "category": "book", "description": "說明", "note": "請收", "r18": true}
	expect(t, admin.do("PUT", base, r18), http.StatusOK)
	if !decode[struct{ R18 bool }](t, stranger.do("GET", "/api/s/"+pub.PublicToken, nil)).R18 {
		t.Fatal("public R18 resource not marked R18 for its visitor")
	}
	r18["r18"] = false
	expect(t, admin.do("PUT", base, r18), http.StatusOK)
	pub = decode[publicState](t, admin.do("PUT", base+"/public", map[string]bool{"public": false}))
	if pub.Public || pub.PublicToken != "" {
		t.Fatalf("made private: %+v", pub)
	}

	// Let only browse, ken sees the files on the page but cannot have them.
	var kenID int64
	for _, u := range users {
		if u.Username == "ken" {
			kenID = u.ID
		}
	}
	setResources := func(level string) {
		t.Helper()
		expect(t, admin.do("PUT", fmt.Sprintf("/api/admin/users/%d/roles", kenID), map[string]any{"roles": roleOf(t, admin, map[string]any{
			"anime": "none", "resources": level, "manga": "none", "r18": false, "canUpload": false, "uploadQuotaBytes": 0,
		})}), http.StatusOK)
	}
	setResources("view")
	viewer.headers = nil
	if decode[struct{ CanDownload bool }](t, viewer.do("GET", base, nil)).CanDownload {
		t.Fatal("ken told he may download")
	}
	expect(t, viewer.do("GET", fmt.Sprintf("%s/files/%d?view=page", base, detail.Files[0].ID), nil), http.StatusOK)
	for _, url := range []string{fmt.Sprintf("%s/files/%d", base, detail.Files[0].ID), base + "/zip"} {
		w = viewer.do("GET", url, nil)
		expect(t, w, http.StatusForbidden)
		if !strings.Contains(w.Body.String(), `"code":"cannot_download"`) {
			t.Fatalf("%s: %s", url, w.Body.String())
		}
	}
	if !decode[struct{ CanDownload bool }](t, friend.do("GET", base, nil)).CanDownload {
		t.Fatal("the uploader told they may not download their own files")
	}
	// Let into nothing, ken does not see the resource area at all.
	setResources("none")
	for _, url := range []string{"/api/resources", base} {
		w = viewer.do("GET", url, nil)
		expect(t, w, http.StatusForbidden)
		if !strings.Contains(w.Body.String(), `"code":"cannot_use_resources"`) {
			t.Fatalf("%s: %s", url, w.Body.String())
		}
	}
	if found := decode[struct{ Resources []any }](t, viewer.do("GET", "/api/search?q=好書", nil)); len(found.Resources) != 0 {
		t.Fatalf("search shows resources: %+v", found)
	}
}

func TestPasswordResetLink(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	friend := inviteFriend(t, h, admin, "mei", true)
	users := decode[[]struct{ ID int64 }](t, admin.do("GET", "/api/admin/users", nil))
	meiID := users[1].ID

	admin.remote = public
	expect(t, admin.do("POST", fmt.Sprintf("/api/admin/users/%d/password-reset", meiID), nil), http.StatusForbidden)
	admin.remote = local
	w := admin.do("POST", fmt.Sprintf("/api/admin/users/%d/password-reset", meiID), nil)
	expect(t, w, http.StatusCreated)
	token := decode[struct{ Token string }](t, w).Token

	other := &client{t: t, h: h, remote: public}
	w = other.do("GET", "/api/password-resets/"+token, nil)
	expect(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"username":"mei"`) {
		t.Fatalf("reset info: %s", w.Body.String())
	}
	expect(t, other.do("POST", "/api/password-resets/"+token, map[string]string{"password": "another long password"}), http.StatusOK)
	if other.cookie == "" {
		t.Fatal("reset should log in")
	}
	expect(t, friend.do("GET", "/api/auth/me", nil), http.StatusUnauthorized)
	expect(t, other.do("GET", "/api/auth/me", nil), http.StatusOK)
	expect(t, other.do("GET", "/api/password-resets/"+token, nil), http.StatusGone)
}
