package netpolicy

import (
	"net/http"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := map[string]Origin{
		"127.0.0.1:5000":         Loopback,
		"[::1]:5000":             Loopback,
		"[::ffff:127.0.0.1]:80":  Loopback,
		"192.168.1.20:5000":      LAN,
		"10.0.0.5:5000":          LAN,
		"172.20.1.1:5000":        LAN,
		"[fe80::1]:5000":         LAN,
		"100.101.102.103:5000":   Tailscale,
		"[fd7a:115c:a1e0::1]:80": Tailscale,
		"100.128.0.1:5000":       Public, // just outside 100.64.0.0/10
		"8.8.8.8:5000":           Public,
		"[2001:4860::1]:5000":    Public,
		"not-an-address":         Public,
	}
	for addr, want := range cases {
		// Tailscale peers reach this computer on its own Tailscale address.
		local := "192.168.1.5:8080"
		if want == Tailscale {
			local = "100.100.1.1:8080"
			if addr[0] == '[' {
				local = "[fd7a:115c:a1e0::5]:8080"
			}
		}
		if got := Classify(addr, local, nil); got != want {
			t.Errorf("Classify(%q, %q) = %s, want %s", addr, local, got, want)
		}
	}
	// The same addresses on the internet side of the router are a provider's
	// carrier-grade NAT, not Tailscale.
	for _, local := range []string{"192.168.1.5:443", ""} {
		if got := Classify("100.101.102.103:5000", local, nil); got != Public {
			t.Errorf("Classify from carrier-grade NAT to %q = %s, want public", local, got)
		}
	}
}

// A program on this computer that passes requests on connects from it too.
func TestClassifyPassedOn(t *testing.T) {
	for _, c := range []struct {
		name   string
		header http.Header
		want   Origin
	}{
		{"none", http.Header{"User-Agent": {"x"}}, Loopback},
		{"Funnel", http.Header{"Tailscale-Funnel-Request": {"?1"}, "X-Forwarded-For": {"203.0.113.9"}}, Public},
		{"cloudflared", http.Header{"Cf-Connecting-Ip": {"203.0.113.9"}}, Public},
		{"cloudflared, the visitor's address stripped", http.Header{"Cdn-Loop": {"cloudflare"}, "Cf-Ray": {"8f00-LAX"}}, Public},
		{"a reverse proxy", http.Header{"X-Forwarded-For": {"203.0.113.9"}}, Public},
		{"Forwarded", http.Header{"Forwarded": {"for=203.0.113.9"}}, Public},
		{"tailnet through serve", http.Header{"Tailscale-User-Login": {"me@example.com"}, "X-Forwarded-For": {"100.101.102.103"},
			"X-Forwarded-Host": {"pc.tail.ts.net"}}, Tailscale},
		{"tailnet over IPv6", http.Header{"Tailscale-User-Login": {"me@example.com"}, "X-Forwarded-For": {"fd7a:115c:a1e0::1"}}, Tailscale},
		{"a login with an internet address", http.Header{"Tailscale-User-Login": {"me@example.com"}, "X-Forwarded-For": {"203.0.113.9"}}, Public},
		{"a login behind a chain", http.Header{"Tailscale-User-Login": {"me@example.com"}, "X-Forwarded-For": {"100.101.102.103, 203.0.113.9"}}, Public},
		{"a second address added", http.Header{"Tailscale-User-Login": {"me@example.com"}, "X-Forwarded-For": {"100.101.102.103", "203.0.113.9"}}, Public},
		{"a second login added", http.Header{"Tailscale-User-Login": {"x", "me@example.com"}, "X-Forwarded-For": {"100.101.102.103"}}, Public},
		{"a login through cloudflared", http.Header{"Tailscale-User-Login": {"me@example.com"}, "X-Forwarded-For": {"100.101.102.103"},
			"Cf-Connecting-Ip": {"203.0.113.9"}}, Public},
	} {
		if got := Classify("127.0.0.1:5000", "127.0.0.1:8080", c.header); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	// A proxy on another computer at home or on the tailnet passes on
	// requests from anywhere too.
	if got := Classify("192.168.1.20:5000", "192.168.1.5:8080", http.Header{"X-Forwarded-For": {"203.0.113.9"}}); got != Public {
		t.Errorf("LAN with a forwarded header: %s", got)
	}
	if got := Classify("100.101.102.104:5000", "100.101.102.103:8080", http.Header{"Tailscale-User-Login": {"me@example.com"},
		"X-Forwarded-For": {"100.101.102.105"}}); got != Public {
		t.Errorf("serve on another tailnet computer: %s", got)
	}
	if got := Classify("192.168.1.20:5000", "192.168.1.5:8080", http.Header{"Cdn-Loop": {"cloudflare"}}); got != Public {
		t.Errorf("cloudflared elsewhere at home: %s", got)
	}
	if got := Classify("192.168.1.20:5000", "192.168.1.5:8080", http.Header{"User-Agent": {"x"}}); got != LAN {
		t.Errorf("LAN: %s", got)
	}
}

func TestAllowsAdmin(t *testing.T) {
	for _, o := range []Origin{Loopback, LAN, Tailscale} {
		if !o.AllowsAdmin() {
			t.Errorf("%s should allow admin", o)
		}
	}
	if Public.AllowsAdmin() {
		t.Error("public must not allow admin")
	}
}

func TestAddressKey(t *testing.T) {
	for ip, want := range map[string]string{
		"203.0.113.9":          "203.0.113.9",
		"::ffff:203.0.113.9":   "::ffff:203.0.113.9",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1::/56",
		"2001:db8:1:ff::ff":    "2001:db8:1::/56",
		"2001:db8:1:100::1":    "2001:db8:1:100::/56",
		"not an address":       "not an address",
	} {
		if got := AddressKey(ip); got != want {
			t.Errorf("AddressKey(%q) = %q, want %q", ip, got, want)
		}
	}
}

func TestHomeHost(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost:8080":       true,
		"127.0.0.1:8080":       true,
		"192.168.1.20":         true,
		"[fe80::1]:8080":       true,
		"desktop-pc:8080":      true,
		"DESKTOP-PC.local":     true,
		"hako.lan:8080":        true,
		"pc.home.arpa":         true,
		"pc.tail1234.ts.net":   true,
		"pc.tail1234.ts.net.":  true,
		"app.localhost":        true,
		"rebind.example:8080":  false,
		"evil.com":             false,
		"192.168.1.20.nip.io":  false,
		"localhost.evil.com":   false,
		"":                     false,
		"notlocal":             true,
		"lan.evil.com":         false,
		"ts.net.evil.com:8080": false,
	} {
		if got := HomeHost(host); got != want {
			t.Errorf("HomeHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestClientIP(t *testing.T) {
	h := func(kv ...string) http.Header {
		header := http.Header{}
		for i := 0; i < len(kv); i += 2 {
			header.Add(kv[i], kv[i+1])
		}
		return header
	}
	for _, c := range []struct {
		remote string
		header http.Header
		want   string
	}{
		{"203.0.113.9:5000", h("Cf-Connecting-Ip", "198.51.100.1"), "203.0.113.9"},                                   // straight from the internet
		{"192.168.1.20:5000", h("X-Forwarded-For", "198.51.100.1"), "198.51.100.1"},                                  // a proxy elsewhere at home
		{"127.0.0.1:5000", nil, "127.0.0.1"},                                                                         // this computer itself
		{"127.0.0.1:5000", h("Cf-Connecting-Ip", "198.51.100.1"), "127.0.0.1"},                                       // a client's own header
		{"127.0.0.1:5000", h("Cf-Connecting-Ip", "198.51.100.9", "X-Forwarded-For", "198.51.100.1"), "198.51.100.1"}, // cloudflared
		{"127.0.0.1:5000", h("X-Forwarded-For", "10.0.0.1, 198.51.100.2"), "198.51.100.2"},                           // the hop the tunnel added
		{"[::1]:5000", h("X-Forwarded-For", "::ffff:198.51.100.3"), "198.51.100.3"},
		{"127.0.0.1:5000", h("Tailscale-Funnel-Request", "?1", "X-Forwarded-For", "junk"), "127.0.0.1"},
	} {
		if got := ClientIP(c.remote, "127.0.0.1:8080", c.header); got != c.want {
			t.Errorf("ClientIP(%s, %v) = %s, want %s", c.remote, c.header, got, c.want)
		}
	}
}
