package main

import (
	"path/filepath"
	"testing"

	"github.com/aaronlin0122/hako/internal/config"
)

func TestParseConfig(t *testing.T) {
	cfg, err := parseConfig("run", nil)
	if err != nil {
		t.Fatal(err)
	}
	def := config.Default()
	if cfg.Addr != def.Addr || cfg.HTTPSAddr != def.HTTPSAddr {
		t.Errorf("no flags gave %+v, want the defaults %+v", cfg, def)
	}
	if !filepath.IsAbs(cfg.DataDir) {
		t.Errorf("data folder %q is not absolute", cfg.DataDir)
	}

	cfg, err = parseConfig("run", []string{"--data", "rel", "--addr", "127.0.0.1:9", "--https-addr", ""})
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := filepath.Abs("rel"); cfg.DataDir != want {
		t.Errorf("data folder = %q, want %q", cfg.DataDir, want)
	}
	if cfg.Addr != "127.0.0.1:9" || cfg.HTTPSAddr != "" {
		t.Errorf("flags gave %+v", cfg)
	}

	if _, err := parseConfig("run", []string{"--nope"}); err == nil {
		t.Error("an unknown flag was accepted")
	}
}
