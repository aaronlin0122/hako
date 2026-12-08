package tray

import "testing"

func TestLocalURL(t *testing.T) {
	cases := map[string]string{
		":8080":          "http://127.0.0.1:8080",
		"0.0.0.0:443":    "http://127.0.0.1:443",
		"[::]:80":        "http://127.0.0.1:80",
		"192.168.1.5:81": "http://192.168.1.5:81",
		"[::1]:8080":     "http://[::1]:8080",
		"garbage":        "http://127.0.0.1:8080",
	}
	for in, want := range cases {
		if got := LocalURL(in); got != want {
			t.Errorf("LocalURL(%q) = %q, want %q", in, got, want)
		}
	}
}
