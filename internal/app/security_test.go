package app

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// totp is the authenticator app's code for key, steps 30-second steps from
// now.
func totp(t *testing.T, key string, steps int64) string {
	t.Helper()
	k, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(key)
	if err != nil {
		t.Fatal(err)
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(time.Now().Unix()/30+steps))
	mac := hmac.New(sha1.New, k)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[off:off+4])&0x7fffffff)%1_000_000)
}

func TestTwoFactorLogin(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	inviteFriend(t, h, admin, "mei", true)

	// Friends cannot turn it on yet.
	mei := &client{t: t, h: h, remote: public}
	expect(t, mei.do("POST", "/api/auth/login", map[string]string{"username": "mei", "password": pw}), http.StatusOK)
	w := mei.do("GET", "/api/auth/two-factor", nil)
	if !strings.Contains(w.Body.String(), `"available":false`) {
		t.Fatalf("friend status: %s", w.Body.String())
	}
	expect(t, mei.do("POST", "/api/auth/two-factor/setup", map[string]string{"password": pw}), http.StatusForbidden)

	w = admin.do("POST", "/api/auth/two-factor/setup", map[string]string{"password": pw})
	expect(t, w, http.StatusOK)
	var setup struct{ Key, URI string }
	json.Unmarshal(w.Body.Bytes(), &setup)
	expect(t, admin.do("POST", "/api/auth/two-factor/enable", map[string]string{"code": "000000"}),
		http.StatusUnprocessableEntity)
	w = admin.do("POST", "/api/auth/two-factor/enable", map[string]string{"code": totp(t, setup.Key, 0)})
	expect(t, w, http.StatusOK)
	var recovery struct{ Codes []string }
	json.Unmarshal(w.Body.Bytes(), &recovery)
	if len(recovery.Codes) != 10 {
		t.Fatalf("recovery codes: %s", w.Body.String())
	}

	// The password alone sets no cookie.
	phone := &client{t: t, h: h, remote: lan}
	w = phone.do("POST", "/api/auth/login", map[string]string{"username": "aaron", "password": pw})
	expect(t, w, http.StatusOK)
	var res struct {
		User      *struct{ Username string }
		Challenge string
	}
	json.Unmarshal(w.Body.Bytes(), &res)
	if res.User != nil || res.Challenge == "" || phone.cookie != "" {
		t.Fatalf("password step: %s, cookie %q", w.Body.String(), phone.cookie)
	}
	expect(t, phone.do("GET", "/api/auth/me", nil), http.StatusUnauthorized)
	expect(t, phone.do("POST", "/api/auth/login/code", map[string]string{"challenge": res.Challenge, "code": "123456"}),
		http.StatusUnprocessableEntity)
	w = phone.do("POST", "/api/auth/login/code", map[string]string{"challenge": res.Challenge, "code": totp(t, setup.Key, 1)})
	expect(t, w, http.StatusOK)
	if phone.cookie == "" {
		t.Fatal("no session after the code")
	}
	expect(t, phone.do("GET", "/api/auth/me", nil), http.StatusOK)
	expect(t, phone.do("POST", "/api/auth/login/code", map[string]string{"challenge": res.Challenge, "code": recovery.Codes[0]}),
		http.StatusGone)

	// Turning it off needs the password and a code.
	expect(t, admin.do("POST", "/api/auth/two-factor/disable", map[string]string{"password": "not the password"}),
		http.StatusUnprocessableEntity)
	w = admin.do("POST", "/api/auth/two-factor/disable", map[string]string{"password": pw})
	expect(t, w, http.StatusUnprocessableEntity)
	if !strings.Contains(w.Body.String(), `"wrong_code"`) {
		t.Fatalf("no code: %s", w.Body.String())
	}
	expect(t, admin.do("POST", "/api/auth/two-factor/disable", map[string]string{"password": pw, "code": recovery.Codes[1]}),
		http.StatusNoContent)

	w = admin.do("GET", "/api/admin/activity?group=accounts", nil)
	for _, want := range []string{`"two_factor_enabled"`, `"two_factor_disabled"`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("log has no %s", want)
		}
	}
	w = admin.do("GET", "/api/admin/activity?group=logins", nil)
	if strings.Count(w.Body.String(), `"detail":{"method":"two_factor"}`) != 2 {
		t.Errorf("logins log: %s", w.Body.String())
	}
}

func TestSessionLifetimes(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	w := admin.do("GET", "/api/admin/session-lifetimes", nil)
	if !strings.Contains(w.Body.String(), `"friendDays":30`) || !strings.Contains(w.Body.String(), `"adminDays":7`) {
		t.Fatalf("defaults: %s", w.Body.String())
	}
	expect(t, admin.do("PUT", "/api/admin/session-lifetimes", map[string]int{"friendDays": 400, "adminDays": 7}),
		http.StatusUnprocessableEntity)
	expect(t, admin.do("PUT", "/api/admin/session-lifetimes", map[string]int{"friendDays": 90, "adminDays": 1}),
		http.StatusOK)
	w = admin.do("GET", "/api/admin/session-lifetimes", nil)
	if !strings.Contains(w.Body.String(), `"friendDays":90`) {
		t.Fatalf("after change: %s", w.Body.String())
	}
	stranger := &client{t: t, h: h, remote: public}
	expect(t, stranger.do("GET", "/api/admin/session-lifetimes", nil), http.StatusForbidden)
}

func TestPasskeysOnlyWhereBrowsersAllowThem(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	expect(t, admin.do("PUT", "/api/admin/network", map[string]string{"host": "hako.example.com"}), http.StatusOK)

	rpID := func(w interface{ Bytes() []byte }) string {
		var out struct {
			Options struct {
				RP   struct{ ID string }
				RPID string `json:"rpId"`
			}
			Ceremony string
		}
		json.Unmarshal(w.Bytes(), &out)
		if out.Ceremony == "" {
			t.Fatalf("no ceremony: %s", w.Bytes())
		}
		if out.Options.RP.ID != "" {
			return out.Options.RP.ID
		}
		return out.Options.RPID
	}

	// http://127.0.0.1 and LAN addresses: browsers refuse, so does hako.
	expect(t, admin.do("POST", "/api/auth/passkeys/begin", map[string]string{"password": pw}), http.StatusConflict)
	w := admin.do("GET", "/api/auth/passkeys", nil)
	if !strings.Contains(w.Body.String(), `"here":""`) {
		t.Fatalf("list on 127.0.0.1: %s", w.Body.String())
	}
	lan := &client{t: t, h: h, remote: lan, host: "192.168.1.10:8080"}
	expect(t, lan.do("POST", "/api/auth/passkey-login/begin", nil), http.StatusConflict)
	// localhost names the site only from this computer.
	spoof := &client{t: t, h: h, remote: lan.remote, host: "localhost:8080"}
	expect(t, spoof.do("POST", "/api/auth/passkey-login/begin", nil), http.StatusConflict)

	here := &client{t: t, h: h, remote: local, host: "localhost:8080", cookie: admin.cookie}
	w = here.do("POST", "/api/auth/passkeys/begin", map[string]string{"password": pw})
	expect(t, w, http.StatusOK)
	if id := rpID(w.Body); id != "localhost" {
		t.Fatalf("rp id %q: %s", id, w.Body.String())
	}
	w = here.do("GET", "/api/auth/passkeys", nil)
	if !strings.Contains(w.Body.String(), `"here":"localhost"`) {
		t.Fatalf("list on localhost: %s", w.Body.String())
	}

	// The public address over HTTPS, from anywhere.
	friend := &client{t: t, h: h, remote: public, host: "hako.example.com"}
	w = friend.do("POST", "/api/auth/passkey-login/begin", nil)
	expect(t, w, http.StatusOK)
	if id := rpID(w.Body); id != "hako.example.com" {
		t.Fatalf("rp id %q", id)
	}
	// Another name pointed at the server is not the site.
	other := &client{t: t, h: h, remote: public, host: "evil.example.net"}
	expect(t, other.do("POST", "/api/auth/passkey-login/begin", nil), http.StatusConflict)

	// A made-up answer is refused and logged.
	w = friend.do("POST", "/api/auth/passkey-login/begin", nil)
	var begun struct{ Ceremony string }
	json.Unmarshal(w.Body.Bytes(), &begun)
	expect(t, friend.do("POST", "/api/auth/passkey-login/finish", map[string]any{
		"ceremony": begun.Ceremony, "credential": map[string]any{"id": "AAAA", "type": "public-key"},
	}), http.StatusUnauthorized)
	expect(t, friend.do("POST", "/api/auth/passkey-login/finish", map[string]any{
		"ceremony": begun.Ceremony, "credential": map[string]any{"id": "AAAA", "type": "public-key"},
	}), http.StatusUnauthorized)
	w = admin.do("GET", "/api/admin/activity?group=logins", nil)
	if !strings.Contains(w.Body.String(), `"detail":{"method":"passkey"}`) {
		t.Fatalf("log: %s", w.Body.String())
	}
}

// A stranger typing a friend's name keeps the account locked, but not the
// friend's own browser out of it.
func TestKnownBrowserSignsInWhileLocked(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	inviteFriend(t, h, admin, "mei", true)
	phone := &client{t: t, h: h, remote: public}
	w := phone.do("POST", "/api/auth/login", map[string]string{"username": "mei", "password": pw})
	expect(t, w, http.StatusOK)
	var device string
	for _, c := range w.Result().Cookies() {
		if c.Name == "__Host-hako_device" && c.Secure && c.HttpOnly {
			device = c.Value
		}
	}
	if device == "" {
		t.Fatalf("no device cookie: %v", w.Result().Cookies())
	}
	for i := range 5 {
		stranger := &client{t: t, h: h, remote: fmt.Sprintf("203.0.113.%d:50000", 20+i)}
		stranger.do("POST", "/api/auth/login", map[string]string{"username": "mei", "password": "wrong password!"})
	}
	elsewhere := &client{t: t, h: h, remote: "198.51.100.7:50000"}
	expect(t, elsewhere.do("POST", "/api/auth/login", map[string]string{"username": "mei", "password": pw}),
		http.StatusTooManyRequests)
	known := &client{t: t, h: h, remote: "198.51.100.8:50000", headers: map[string]string{"Cookie": "__Host-hako_device=" + device}}
	expect(t, known.do("POST", "/api/auth/login", map[string]string{"username": "mei", "password": pw}), http.StatusOK)
	// Not over plain HTTP, where the host-only cookie is never sent.
	planted := &client{t: t, h: h, remote: lan, headers: map[string]string{"Cookie": "__Host-hako_device=" + device}}
	if got := planted.do("GET", "/api/auth/me", nil); got.Code != http.StatusUnauthorized {
		t.Fatalf("a device cookie is no session: %d", got.Code)
	}
}
