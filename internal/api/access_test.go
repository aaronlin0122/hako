package api

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/secret"
)

// publicOps are the operations anyone may call without signing in: signing
// in itself, invites, password resets, share links, and first-run setup.
// adminOnly are the admin's operations outside /admin/, each with a body
// that passes its schema, so the handler decides.
var adminOnly = map[string]string{"setResourcePublic": `{"public":true}`, "beginTwoFactor": `{"password":"x"}`}

var publicOps = map[string]bool{
	"getStatus": true, "setup": true,
	"login": true, "loginWithCode": true, "logout": true,
	"beginPasskeyLogin": true, "finishPasskeyLogin": true,
	"getInvite": true, "acceptInvite": true,
	"getPasswordReset": true, "resetPassword": true,
	"openShare": true, "unlockShare": true, "shareFile": true, "shareZip": true, "shareCover": true,
	"shareMangaVolume": true, "shareMangaPage": true, "shareMangaDownload": true, "shareMangaZip": true,
	"shareAnimePlayback": true, "shareAnimeVideo": true, "shareAnimeHLSMaster": true, "shareAnimeHLSPlaylist": true, "shareAnimeHLSSegment": true,
	"shareAnimeSubtitle": true, "shareAnimeFont": true, "shareAnimeThumbnail": true, "shareAnimeStoryboard": true,
	"shareAnimeBackdrop": true, "shareAnimeDownload": true, "shareAnimeZip": true,
}

// TestAccessRules sends every operation the requests it must refuse, before
// any handler runs: admin operations from the internet or from a friend,
// signed-in operations without a session, and anime to a friend who may
// not watch it. A new operation is covered without being listed here.
func TestAccessRules(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	box, err := secret.OpenBox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	accounts := auth.NewService(conn, box)
	const password = "correct horse battery"
	admin, err := accounts.Setup(ctx, "admin", "Admin", password)
	if err != nil {
		t.Fatal(err)
	}
	// Each friend gets their own role; the base role grants nothing.
	roles, err := accounts.Roles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.UpdateRole(ctx, roles[0].ID, "", auth.Permissions{}); err != nil {
		t.Fatal(err)
	}
	session := func(name string, p auth.Permissions) string {
		role, err := accounts.CreateRole(ctx, name, p)
		if err != nil {
			t.Fatal(err)
		}
		invite, _, err := accounts.CreateInvite(ctx, admin.ID, "", []int64{role.ID})
		if err != nil {
			t.Fatal(err)
		}
		u, err := accounts.AcceptInvite(ctx, invite, name, name, password)
		if err != nil {
			t.Fatal(err)
		}
		token, err := accounts.StartSession(ctx, u.ID, auth.Client{IP: "127.0.0.1"})
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	adminToken, err := accounts.StartSession(ctx, admin.ID, auth.Client{IP: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	friend := session("friend", auth.Permissions{Anime: auth.AccessView, Resources: auth.AccessDownload, CanUpload: true})
	reader := session("reader", auth.Permissions{})

	mux := http.NewServeMux()
	api := New(mux, Deps{Auth: accounts, Version: "test"})

	const (
		loopback = "127.0.0.1:50000"
		internet = "203.0.113.7:50000"
	)
	param := regexp.MustCompile(`\{[^}]+\}`)
	host := "localhost:8080"
	tunnel := false
	// A handler reached here meets services the test left out and panics:
	// that reads as status 0.
	send := func(method, path, from, token string, payload ...string) (code int, body string) {
		defer func() {
			if recover() != nil {
				code, body = 0, "the handler ran"
			}
		}()
		var in io.Reader
		if len(payload) > 0 {
			in = strings.NewReader(payload[0])
		}
		req := httptest.NewRequest(method, Prefix+param.ReplaceAllString(path, "1"), in)
		if in != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		req.RemoteAddr, req.Host = from, host
		cookie := sessionCookie
		if tunnel {
			req.TLS, cookie = &tls.ConnectionState{}, hostSessionCookie
		}
		if token != "" {
			req.Header.Set("Cookie", cookie+"="+token)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}

	seen := 0
	for path, item := range api.OpenAPI().Paths {
		for method, op := range operations(item) {
			seen++
			name := method + " " + path
			switch {
			// The library's files are the admin's until roles share them.
			case strings.HasPrefix(path, "/admin/") || strings.HasPrefix(path, "/files"):
				if code, body := send(method, path, internet, adminToken); code != http.StatusForbidden || !strings.Contains(body, "admin_origin") {
					t.Errorf("%s from the internet as admin: %d %s", name, code, body)
				}
				// A page elsewhere that turned its own name to this
				// computer's address (DNS rebinding) is the internet.
				host = "rebind.example:8080"
				if code, body := send(method, path, loopback, adminToken); code != http.StatusForbidden || !strings.Contains(body, "admin_host") {
					t.Errorf("%s under another site's name: %d %s", name, code, body)
				}
				host = "localhost:8080"
				// HTTPS from this computer is a tunnel passing on a
				// request from the internet, headers or none.
				tunnel = true
				if code, body := send(method, path, loopback, adminToken); code != http.StatusForbidden || !strings.Contains(body, "admin_origin") {
					t.Errorf("%s through a tunnel: %d %s", name, code, body)
				}
				tunnel = false
				if code, body := send(method, path, loopback, friend); code != http.StatusForbidden || !strings.Contains(body, "admin_only") {
					t.Errorf("%s as a friend: %d %s", name, code, body)
				}
				if code, _ := send(method, path, loopback, ""); code != http.StatusUnauthorized {
					t.Errorf("%s signed out: %d", name, code)
				}
			case publicOps[op.OperationID]:
				// Reached by anyone; its own handler checks what it needs.
			default:
				if code, _ := send(method, path, loopback, ""); code != http.StatusUnauthorized {
					t.Errorf("%s signed out: %d, want 401", name, code)
				}
				if strings.HasPrefix(path, "/anime/") || strings.HasPrefix(path, "/manga/") {
					if code, _ := send(method, path, loopback, reader); code != http.StatusForbidden {
						t.Errorf("%s as a friend who may not watch or read: %d, want 403", name, code)
					}
				}
				if payload, ok := adminOnly[op.OperationID]; ok {
					if code, body := send(method, path, loopback, friend, payload); code != http.StatusForbidden || !strings.Contains(body, "admin_only") {
						t.Errorf("%s as a friend: %d %s", name, code, body)
					}
				}
			}
		}
	}
	if seen < 100 {
		t.Errorf("only %d operations checked", seen)
	}
}

func operations(item *huma.PathItem) map[string]*huma.Operation {
	ops := map[string]*huma.Operation{}
	for method, op := range map[string]*huma.Operation{
		http.MethodGet: item.Get, http.MethodPost: item.Post, http.MethodPut: item.Put,
		http.MethodPatch: item.Patch, http.MethodDelete: item.Delete,
	} {
		if op != nil {
			ops[method] = op
		}
	}
	return ops
}

// TestDownloadsHoldUpdates: every download, of a file or a ZIP, counts as
// a transfer an update waits for, a new one included.
func TestDownloadsHoldUpdates(t *testing.T) {
	api := New(http.NewServeMux(), Deps{})
	for _, item := range api.OpenAPI().Paths {
		for _, op := range operations(item) {
			id := strings.ToLower(op.OperationID)
			if (strings.Contains(id, "download") || strings.Contains(id, "zip")) &&
				!strings.HasPrefix(id, "list") && !transferOps[op.OperationID] {
				t.Errorf("%s is not in transferOps", op.OperationID)
			}
		}
	}
}
