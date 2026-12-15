package app

import (
	"cmp"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/anime"
	"github.com/aaronlin0122/hako/internal/api"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/backup"
	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/files"
	"github.com/aaronlin0122/hako/internal/inbox"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/manga"
	"github.com/aaronlin0122/hako/internal/media"
	"github.com/aaronlin0122/hako/internal/music"
	"github.com/aaronlin0122/hako/internal/netpolicy"
	"github.com/aaronlin0122/hako/internal/presence"
	"github.com/aaronlin0122/hako/internal/publicnet"
	"github.com/aaronlin0122/hako/internal/resources"
	"github.com/aaronlin0122/hako/internal/secret"
	"github.com/aaronlin0122/hako/internal/share"
	"github.com/aaronlin0122/hako/internal/tmdb"
)

const (
	local  = "127.0.0.1:50000"
	lan    = "192.168.1.20:50000"
	public = "203.0.113.9:50000"
)

type client struct {
	t      *testing.T
	h      http.Handler
	remote string
	// cookie is the session token, sent in the cookie the request's scheme
	// reads.
	cookie  string
	headers map[string]string
	// plain sends a request from the internet over HTTP instead of the
	// HTTPS that friends use.
	plain bool
	// host is the Host header; localhost:8080 when empty.
	host string
}

func (c *client) do(method, path string, body any) *httptest.ResponseRecorder {
	c.t.Helper()
	var r *http.Request
	if raw, ok := body.(rawBody); ok {
		r = httptest.NewRequest(method, path, strings.NewReader(string(raw)))
		r.Header.Set("Content-Type", "application/octet-stream")
	} else if body != nil {
		b, _ := json.Marshal(body)
		r = httptest.NewRequest(method, path, strings.NewReader(string(b)))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	r.RemoteAddr, r.Host = c.remote, cmp.Or(c.host, "localhost:8080")
	if netpolicy.Classify(c.remote, "", nil) == netpolicy.Public && !c.plain {
		r.TLS = &tls.ConnectionState{}
	}
	if c.cookie != "" {
		name := "hako_session"
		if r.TLS != nil {
			name = "__Host-hako_session"
		}
		r.Header.Set("Cookie", name+"="+c.cookie)
	}
	for k, v := range c.headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	// The session cookie: hako_session, or __Host-hako_session over HTTPS.
	for _, ck := range w.Result().Cookies() {
		if strings.TrimPrefix(ck.Name, "__Host-") != "hako_session" {
			continue
		}
		c.cookie = ck.Value
		if ck.MaxAge < 0 {
			c.cookie = ""
		}
	}
	return w
}

// rawBody is sent as it is instead of as JSON.
type rawBody string

func expect(t *testing.T, w *httptest.ResponseRecorder, status int) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status %d, want %d: %s", w.Code, status, w.Body.String())
	}
}

// newHandler builds the app on a fresh database. tools nil runs it as on
// a PC without ffmpeg.
func newHandler(t *testing.T, tools *media.Tools) http.Handler {
	t.Helper()
	return Handler(newDeps(t, tools))
}

// newDeps opens every service on a fresh database in a temporary folder.
func newDeps(t *testing.T, tools *media.Tools) api.Deps {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	lib := library.NewService(conn)
	runner := jobs.New(conn)
	cache := t.TempDir()
	box, err := secret.OpenBox(cache)
	if err != nil {
		t.Fatal(err)
	}
	// No key: TMDB is never asked.
	tm := tmdb.New(conn, box)
	opts := anime.Options{TMDB: tm, Library: lib, Bangumi: fakeBangumi(t), Jobs: runner,
		PosterDir: filepath.Join(cache, "posters"), MediaDir: filepath.Join(cache, "media")}
	if tools != nil {
		st, err := media.NewStreamer(tools, filepath.Join(cache, "stream"))
		if err != nil {
			t.Fatal(err)
		}
		go st.Run(t.Context())
		opts.Tools, opts.Streamer = tools, st
	}
	shares := share.NewService(conn, box)
	public, err := publicnet.New(t.Context(), conn, publicnet.Options{
		CertDir: filepath.Join(cache, "certs"),
		Box:     box,
		// Nothing listens there: tests never reach Let's Encrypt.
		Directory: "http://127.0.0.1:1/directory",
	})
	if err != nil {
		t.Fatal(err)
	}
	resourceSvc := resources.NewService(conn, resources.Options{Library: lib, Jobs: runner, Shares: shares,
		CoverDir: filepath.Join(cache, "covers")})
	animeSvc := anime.NewService(conn, opts)
	musicSvc := music.NewService(conn, lib)
	mangaSvc := manga.NewService(conn, manga.Options{Library: lib, Bangumi: opts.Bangumi, Jobs: runner,
		Uploads: resourceSvc, CoverDir: filepath.Join(cache, "manga-covers"), OldViewDir: filepath.Join(cache, "manga-pages")})
	deps := api.Deps{
		Auth:     auth.NewService(conn, box),
		Activity: activity.NewService(conn),
		Library:  lib,
		Anime:    animeSvc,
		Manga:    mangaSvc,
		Music:    musicSvc,
		Files: files.NewService(conn, files.Options{Library: lib, Resources: resourceSvc, Anime: animeSvc,
			Manga: mangaSvc, Music: musicSvc, Jobs: runner}),
		TMDB:      tm,
		Jobs:      runner,
		Resources: resourceSvc,
		Inbox:     inbox.NewService(conn, lib),
		Shares:    shares,
		Public:    public,
		Backup:    backup.New(backup.Options{DB: conn, DataDir: cache, CertDir: filepath.Join(cache, "certs")}),
		Presence:  presence.New(),
		Version:   "test",
	}
	// Started once every service has registered its handlers, as at start.
	go func() { runner.Run(t.Context()) }()
	return deps
}

const pw = "correct horse battery"

func setupAdmin(t *testing.T, h http.Handler) *client {
	// Setup is made at localhost; later requests at this computer's
	// address, where browsers keep no passkeys.
	admin := &client{t: t, h: h, remote: local}
	expect(t, admin.do("POST", "/api/setup", map[string]string{
		"username": "aaron", "displayName": "Aaron", "password": pw,
		"libraryRoot": filepath.Join(t.TempDir(), "Library"),
	}), http.StatusOK)
	admin.host = "127.0.0.1:8080"
	// Friends may do only what the roles a test gives them grant.
	roles := decode[[]struct{ ID int64 }](t, admin.do("GET", "/api/admin/roles", nil))
	expect(t, admin.do("PUT", fmt.Sprintf("/api/admin/roles/%d", roles[0].ID), map[string]any{
		"name": "", "permissions": rolePermissions(nil)}), http.StatusOK)
	return admin
}

// rolePermissions are p with what it leaves out: nothing, but share links
// to what one may download, as friends could before roles.
func rolePermissions(p map[string]any) map[string]any {
	out := map[string]any{"anime": "none", "resources": "none", "manga": "none", "music": "none", "r18": false, "canUpload": false,
		"uploadQuotaBytes": 0, "canOrganize": false, "canTrash": false, "skipReview": false, "canShare": p != nil}
	for k, v := range p {
		out[k] = v
	}
	return out
}

var roleCount int

// roleOf makes a role granting p and returns it as a list of roles.
func roleOf(t *testing.T, admin *client, p map[string]any) []int64 {
	t.Helper()
	roleCount++
	w := admin.do("POST", "/api/admin/roles", map[string]any{"name": fmt.Sprint("role ", roleCount), "permissions": rolePermissions(p)})
	expect(t, w, http.StatusCreated)
	return []int64{decode[struct{ ID int64 }](t, w).ID}
}

func TestSetupOnlyFromThisComputer(t *testing.T) {
	h := newHandler(t, nil)
	body := map[string]string{"username": "aaron", "displayName": "Aaron", "password": pw, "libraryRoot": filepath.Join(t.TempDir(), "L")}

	w := (&client{t: t, h: h, remote: lan}).do("GET", "/api/system/status", nil)
	expect(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"setupRequired":true`) || !strings.Contains(w.Body.String(), `"origin":"lan"`) {
		t.Fatalf("status body: %s", w.Body.String())
	}

	expect(t, (&client{t: t, h: h, remote: lan}).do("POST", "/api/setup", body), http.StatusForbidden)
	// A page whose own name points at this computer reaches it from here
	// too, under that name: refused.
	expect(t, (&client{t: t, h: h, remote: local, host: "rebind.example:8080"}).do("POST", "/api/setup", body),
		http.StatusForbidden)
	admin := &client{t: t, h: h, remote: local, host: "127.0.0.1:8080"}
	expect(t, admin.do("POST", "/api/setup", body), http.StatusOK)
	if admin.cookie == "" {
		t.Fatal("setup should log the admin in")
	}
	expect(t, admin.do("GET", "/api/auth/me", nil), http.StatusOK)
	expect(t, (&client{t: t, h: h, remote: local, host: "localhost"}).do("POST", "/api/setup", body), http.StatusConflict)
}

func TestAdminOnlyFromTrustedNetworks(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	expect(t, admin.do("GET", "/api/admin/users", nil), http.StatusOK)

	admin.remote = lan
	expect(t, admin.do("GET", "/api/admin/users", nil), http.StatusOK)

	// Same valid session, but from the internet.
	admin.remote = public
	expect(t, admin.do("GET", "/api/admin/users", nil), http.StatusForbidden)
	expect(t, admin.do("GET", "/api/auth/me", nil), http.StatusOK)
}

func TestInviteFlowAndRoles(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)

	w := admin.do("POST", "/api/admin/invites", map[string]any{
		"note":  "表妹",
		"roles": roleOf(t, admin, map[string]any{"anime": "view", "resources": "download", "manga": "none", "r18": false, "canUpload": false, "uploadQuotaBytes": 0}),
	})
	expect(t, w, http.StatusCreated)
	var created struct {
		Token string `json:"token"`
	}
	json.Unmarshal(w.Body.Bytes(), &created)

	friend := &client{t: t, h: h, remote: public}
	w = friend.do("GET", "/api/invites/"+created.Token, nil)
	expect(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"invitedBy":"Aaron"`) {
		t.Fatalf("preview: %s", w.Body.String())
	}
	expect(t, friend.do("POST", "/api/invites/"+created.Token+"/accept", map[string]string{
		"username": "mei_c", "displayName": "表妹", "password": "short",
	}), http.StatusUnprocessableEntity)
	expect(t, friend.do("POST", "/api/invites/"+created.Token+"/accept", map[string]string{
		"username": "mei_c", "displayName": "表妹", "password": pw,
	}), http.StatusOK)
	expect(t, friend.do("GET", "/api/auth/me", nil), http.StatusOK)
	expect(t, friend.do("GET", "/api/invites/"+created.Token, nil), http.StatusGone)

	// A friend is not an admin, even from the home network.
	friend.remote = lan
	expect(t, friend.do("GET", "/api/admin/users", nil), http.StatusForbidden)

	expect(t, friend.do("POST", "/api/auth/logout", nil), http.StatusNoContent)
	expect(t, friend.do("GET", "/api/auth/me", nil), http.StatusUnauthorized)

	login := &client{t: t, h: h, remote: public}
	expect(t, login.do("POST", "/api/auth/login", map[string]string{"username": "mei_c", "password": "wrong password!"}), http.StatusUnauthorized)
	expect(t, login.do("POST", "/api/auth/login", map[string]string{"username": "mei_c", "password": pw}), http.StatusOK)
	expect(t, login.do("GET", "/api/auth/me", nil), http.StatusOK)
}

var newInvite = map[string]any{"note": "", "roles": []int64{}}

func TestCrossSiteRequestsRefused(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	admin.headers = map[string]string{"Origin": "https://evil.example"}
	expect(t, admin.do("POST", "/api/admin/invites", newInvite), http.StatusForbidden)

	admin.headers = map[string]string{"Sec-Fetch-Site": "cross-site"}
	expect(t, admin.do("POST", "/api/auth/logout", nil), http.StatusForbidden)

	// Same origin is fine.
	admin.headers = map[string]string{"Origin": "http://127.0.0.1:8080", "Sec-Fetch-Site": "same-origin"}
	expect(t, admin.do("POST", "/api/admin/invites", newInvite), http.StatusCreated)
}

func TestSecurityHeadersAndSPAFallback(t *testing.T) {
	h := newHandler(t, nil)
	c := &client{t: t, h: h, remote: lan}
	w := c.do("GET", "/admin/users", nil)
	if w.Header().Get("Content-Security-Policy") == "" || w.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing security headers: %v", w.Header())
	}
	// Without a built front end the fallback explains what to do; with one it
	// serves index.html. Either way it is not a 404.
	if w.Code == http.StatusNotFound {
		t.Fatalf("client route returned 404")
	}
	expect(t, c.do("GET", "/missing.js", nil), http.StatusNotFound)
	expect(t, c.do("GET", "/api/nope", nil), http.StatusNotFound)
}

// Every admin operation, as the OpenAPI document lists them, turns away the
// admin from the internet and a friend at home, before reading its input.
func TestEveryAdminRouteChecksRoleAndOrigin(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)

	w := admin.do("POST", "/api/admin/invites", map[string]any{
		"note":  "朋友",
		"roles": roleOf(t, admin, map[string]any{"anime": "view", "resources": "download", "manga": "none", "r18": false, "canUpload": true, "uploadQuotaBytes": 0}),
	})
	expect(t, w, http.StatusCreated)
	var invite struct {
		Token string `json:"token"`
	}
	json.Unmarshal(w.Body.Bytes(), &invite)
	friend := &client{t: t, h: h, remote: lan}
	expect(t, friend.do("POST", "/api/invites/"+invite.Token+"/accept", map[string]string{
		"username": "friend_a", "displayName": "朋友", "password": "a long enough password",
	}), http.StatusOK)

	w = admin.do("GET", "/api/openapi.json", nil)
	expect(t, w, http.StatusOK)
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	param := regexp.MustCompile(`\{[^}]+\}`)
	checked := 0
	for path, ops := range doc.Paths {
		if !strings.HasPrefix(path, "/admin") {
			continue
		}
		url := "/api" + param.ReplaceAllString(path, "1")
		for method := range ops {
			method = strings.ToUpper(method)
			outside := &client{t: t, h: h, remote: public, cookie: admin.cookie}
			if w := outside.do(method, url, nil); w.Code != http.StatusForbidden {
				t.Errorf("%s %s from the internet: %d", method, path, w.Code)
			}
			if w := friend.do(method, url, nil); w.Code != http.StatusForbidden {
				t.Errorf("%s %s as a friend: %d", method, path, w.Code)
			}
			nobody := &client{t: t, h: h, remote: lan}
			if w := nobody.do(method, url, nil); w.Code != http.StatusUnauthorized {
				t.Errorf("%s %s logged out: %d", method, path, w.Code)
			}
			checked++
		}
	}
	if checked < 50 {
		t.Fatalf("only %d admin operations found", checked)
	}
}
