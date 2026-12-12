package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefault(t *testing.T) {
	t.Setenv("HAKO_DATA", "/srv/hako")
	t.Setenv("HAKO_ADDR", "")
	t.Setenv("HAKO_HTTPS_ADDR", "")
	c := Default()
	// An empty HAKO_ADDR keeps the default; an empty HAKO_HTTPS_ADDR turns
	// the public address off.
	if c.DataDir != "/srv/hako" || c.Addr != ":8080" || c.HTTPSAddr != "" {
		t.Fatalf("with variables: %+v", c)
	}
}

func TestDefaultHTTPS(t *testing.T) {
	t.Setenv("HAKO_HTTPS_ADDR", "") // restored after the test
	os.Unsetenv("HAKO_HTTPS_ADDR")
	if c := Default(); c.HTTPSAddr != ":443" {
		t.Fatalf("https address without the variable: %q", c.HTTPSAddr)
	}
	if got := (Config{DataDir: "d"}).DBPath(); got != filepath.Join("d", "hako.db") {
		t.Fatalf("database path: %q", got)
	}
}
