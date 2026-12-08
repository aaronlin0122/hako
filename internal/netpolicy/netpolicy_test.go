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
		if got := Classify(addr); got != want {
			t.Errorf("Classify(%q) = %s, want %s", addr, got, want)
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
