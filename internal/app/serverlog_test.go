package app

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestServerLogQuietsHandshakes(t *testing.T) {
	var out bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	l := newServerLog()
	l.Printf(`http: TLS handshake error from 192.0.2.1:4000: host "lain.bgm.tv" is not hako's public name`)
	l.Printf("http: TLS handshake error from 192.0.2.1:4001: acme/autocert: missing server name")
	l.Printf("http: panic serving 192.0.2.1:4002: boom")

	got := out.String()
	if strings.Contains(got, "handshake") {
		t.Errorf("handshake errors were logged: %s", got)
	}
	if !strings.Contains(got, "level=WARN") || !strings.Contains(got, "panic serving") {
		t.Errorf("other server errors should stay warnings, got: %s", got)
	}
}
