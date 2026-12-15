package netpolicy

import "testing"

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
		if got := Classify(addr, local); got != want {
			t.Errorf("Classify(%q, %q) = %s, want %s", addr, local, got, want)
		}
	}
	// The same addresses on the internet side of the router are a provider's
	// carrier-grade NAT, not Tailscale.
	for _, local := range []string{"192.168.1.5:443", ""} {
		if got := Classify("100.101.102.103:5000", local); got != Public {
			t.Errorf("Classify from carrier-grade NAT to %q = %s, want public", local, got)
		}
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
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::/64",
		"2001:db8:1:2::ff":     "2001:db8:1:2::/64",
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
