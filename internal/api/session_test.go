package api

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/secret"
)

func TestSessionTokens(t *testing.T) {
	for _, c := range []struct {
		name   string
		header string
		secure bool
		want   []string
	}{
		{"one", "hako_session=a", false, []string{"a"}},
		{"every plain one", "hako_session=planted; hako_session=mine", false, []string{"planted", "mine"}},
		{"a malformed cookie hides nothing", "a@b=1; hako_session=mine", false, []string{"mine"}},
		{"none", "other=1", false, nil},
		{"bounded", "hako_session=1; hako_session=2; hako_session=3; hako_session=4; hako_session=5", false,
			[]string{"1", "2", "3", "4"}},
		{"HTTPS reads the host-only one", "hako_session=planted; __Host-hako_session=mine", true, []string{"mine"}},
		{"HTTPS ignores a plain one", "hako_session=planted", true, nil},
	} {
		if got := sessionTokens(c.header, c.secure); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSessionCookieOverHTTPS(t *testing.T) {
	if c := newSessionCookie("t", true); c.Name != hostSessionCookie || c.Path != "/" || c.Domain != "" || !c.Secure {
		t.Errorf("HTTPS cookie %+v is not a valid __Host- cookie", c)
	}
	if c := newSessionCookie("t", false); c.Name != sessionCookie || c.Secure {
		t.Errorf("plain HTTP cookie %+v", c)
	}
}

// Over HTTPS a plain session cookie, which a stranger could have planted, is
// not a session.
func TestPlainCookieOverHTTPS(t *testing.T) {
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
	admin, err := accounts.Setup(ctx, "admin", "Admin", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	token, err := accounts.StartSession(ctx, admin.ID, auth.Client{IP: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	New(mux, Deps{Auth: accounts, Version: "test"})

	for _, c := range []struct {
		cookie string
		want   int
	}{
		{"hako_session=" + token, http.StatusUnauthorized},
		{"hako_session=planted; __Host-hako_session=" + token, http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodGet, Prefix+"/auth/sessions", nil)
		req.RemoteAddr = "127.0.0.1:50000"
		req.TLS = &tls.ConnectionState{}
		req.Header.Set("Cookie", c.cookie)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.cookie, rec.Code, c.want)
		}
		if c.want == http.StatusOK && !strings.Contains(rec.Body.String(), `"current":true`) {
			t.Errorf("this device is not marked: %s", rec.Body)
		}
	}
}

// A session that cannot be read is not a session that ended: the client
// logs out on a 401, so a database fault answers 500.
func TestUnreadableSessionIsNotLoggedOut(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	box, err := secret.OpenBox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	accounts := auth.NewService(conn, box)
	admin, err := accounts.Setup(ctx, "admin", "Admin", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	token, err := accounts.StartSession(ctx, admin.ID, auth.Client{IP: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	New(mux, Deps{Auth: accounts, Version: "test"})
	conn.Close()

	req := httptest.NewRequest(http.MethodGet, Prefix+"/auth/me", nil)
	req.RemoteAddr = "127.0.0.1:50000"
	req.Header.Set("Cookie", "hako_session="+token)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	// Nor does logging out claim to have ended it.
	req = httptest.NewRequest(http.MethodPost, Prefix+"/auth/logout", nil)
	req.RemoteAddr = "127.0.0.1:50000"
	req.Header.Set("Cookie", "hako_session="+token)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("logout: status %d, cookies %v", rec.Code, rec.Result().Cookies())
	}
}
