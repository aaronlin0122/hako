package app

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestHTTPSFromTheInternet(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)

	// Without a public address, plain HTTP from the internet is refused.
	plain := &client{t: t, h: h, remote: public, plain: true}
	expect(t, plain.do("GET", "/resources", nil), http.StatusForbidden)
	expect(t, (&client{t: t, h: h, remote: lan}).do("GET", "/api/system/status", nil), http.StatusOK)

	expect(t, admin.do("PUT", "/api/admin/network", map[string]string{"host": "https://example.com/x"}),
		http.StatusUnprocessableEntity)
	w := admin.do("PUT", "/api/admin/network", map[string]string{"host": " Hako.Example.com "})
	expect(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"host":"hako.example.com"`) {
		t.Fatalf("network: %s", w.Body.String())
	}
	w = admin.do("GET", "/api/system/status", nil)
	if !strings.Contains(w.Body.String(), `"publicUrl":"https://hako.example.com"`) {
		t.Fatalf("status: %s", w.Body.String())
	}

	// With one, plain HTTP pages move to it; other methods are still refused.
	w = plain.do("GET", "/resources?category=book", nil)
	expect(t, w, http.StatusPermanentRedirect)
	if loc := w.Header().Get("Location"); loc != "https://hako.example.com/resources?category=book" {
		t.Fatalf("redirect to %q", loc)
	}
	expect(t, plain.do("POST", "/api/auth/login", map[string]string{"username": "aaron", "password": pw}),
		http.StatusForbidden)

	// Over HTTPS browsers are told to stay on HTTPS.
	w = (&client{t: t, h: h, remote: public}).do("GET", "/api/system/status", nil)
	expect(t, w, http.StatusOK)
	if w.Header().Get("Strict-Transport-Security") == "" {
		t.Fatal("no HSTS header over HTTPS")
	}
	// The network settings are admin-only, from home.
	expect(t, (&client{t: t, h: h, remote: public, cookie: admin.cookie}).do("GET", "/api/admin/network", nil),
		http.StatusForbidden)
}

func TestLoginLockoutAndAccessLog(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	inviteFriend(t, h, admin, "mei", true)

	stranger := &client{t: t, h: h, remote: public}
	wrong := map[string]string{"username": "mei", "password": "not the password"}
	for i := range 4 {
		w := stranger.do("POST", "/api/auth/login", wrong)
		expect(t, w, http.StatusUnauthorized)
		if warned := strings.Contains(w.Body.String(), `"code":"invalid_credentials_near_lock"`); warned != (i >= 2) {
			t.Fatalf("failure %d: %s", i+1, w.Body.String())
		}
	}
	w := stranger.do("POST", "/api/auth/login", wrong)
	expect(t, w, http.StatusTooManyRequests)
	if w.Header().Get("Retry-After") != "60" || !strings.Contains(w.Body.String(), `"params":{"minutes":1}`) {
		t.Fatalf("lock: %v %s", w.Header(), w.Body.String())
	}
	// The right password does not help while locked, from the internet.
	right := map[string]string{"username": "mei", "password": pw}
	expect(t, (&client{t: t, h: h, remote: "198.51.100.7:1"}).do("POST", "/api/auth/login", right),
		http.StatusTooManyRequests)
	// From home it does.
	expect(t, (&client{t: t, h: h, remote: lan}).do("POST", "/api/auth/login", right), http.StatusOK)

	w = admin.do("GET", "/api/admin/login-locks", nil)
	expect(t, w, http.StatusOK)
	var locks []struct{ Kind, Value string }
	json.Unmarshal(w.Body.Bytes(), &locks)
	if len(locks) != 2 {
		t.Fatalf("locks: %s", w.Body.String())
	}
	for _, l := range locks {
		expect(t, admin.do("POST", "/api/admin/login-locks/lift", map[string]string{"kind": l.Kind, "value": l.Value}),
			http.StatusNoContent)
	}
	expect(t, stranger.do("POST", "/api/auth/login", right), http.StatusOK)

	w = admin.do("GET", "/api/admin/activity?group=logins", nil)
	expect(t, w, http.StatusOK)
	var entries []struct {
		Action, Actor, IP, Origin string
	}
	json.Unmarshal(w.Body.Bytes(), &entries)
	count := map[string]int{}
	for _, e := range entries {
		count[e.Action]++
	}
	if count["login_failed"] != 4 || count["login_locked"] != 2 || count["login"] != 2 {
		t.Fatalf("login entries: %+v", count)
	}
	if e := entries[0]; e.Action != "login" || e.Actor != "mei" || e.IP != "203.0.113.9" || e.Origin != "public" {
		t.Fatalf("newest entry: %+v", e)
	}
	w = admin.do("GET", "/api/admin/activity?group=accounts", nil)
	for _, want := range []string{`"setup"`, `"invite_created"`, `"invite_accepted"`, `"lock_lifted"`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("accounts log has no %s: %s", want, w.Body.String())
		}
	}
}

func TestDevicesAndPassword(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	phone := inviteFriend(t, h, admin, "mei", true)
	laptop := &client{t: t, h: h, remote: public}
	expect(t, laptop.do("POST", "/api/auth/login", map[string]string{"username": "mei", "password": pw}), http.StatusOK)

	w := laptop.do("GET", "/api/auth/sessions", nil)
	expect(t, w, http.StatusOK)
	var devices []struct {
		ID      int64
		IP      string
		Current bool
	}
	json.Unmarshal(w.Body.Bytes(), &devices)
	if len(devices) != 2 || !devices[0].Current || devices[1].Current || devices[1].IP != "203.0.113.9" {
		t.Fatalf("devices: %s", w.Body.String())
	}
	// Someone else's device cannot be ended; one's own can.
	expect(t, admin.do("DELETE", "/api/auth/sessions/"+strconv.FormatInt(devices[1].ID, 10), nil), http.StatusNotFound)
	expect(t, laptop.do("DELETE", "/api/auth/sessions/"+strconv.FormatInt(devices[1].ID, 10), nil), http.StatusNoContent)
	expect(t, phone.do("GET", "/api/auth/me", nil), http.StatusUnauthorized)

	expect(t, laptop.do("PUT", "/api/auth/password", map[string]string{"current": "nope", "next": "another long one"}),
		http.StatusUnprocessableEntity)
	expect(t, laptop.do("PUT", "/api/auth/password", map[string]string{"current": pw, "next": "short"}),
		http.StatusUnprocessableEntity)
	expect(t, laptop.do("PUT", "/api/auth/password", map[string]string{"current": pw, "next": "another long one"}),
		http.StatusNoContent)
	expect(t, laptop.do("GET", "/api/auth/me", nil), http.StatusOK)

	// The display name can change; blank is refused.
	expect(t, laptop.do("PUT", "/api/auth/display-name", map[string]string{"displayName": "   "}),
		http.StatusUnprocessableEntity)
	expect(t, laptop.do("PUT", "/api/auth/display-name", map[string]string{"displayName": " 小明 "}),
		http.StatusNoContent)
	if name := decode[struct{ DisplayName string }](t, laptop.do("GET", "/api/auth/me", nil)).DisplayName; name != "小明" {
		t.Fatalf("display name = %q", name)
	}
}
