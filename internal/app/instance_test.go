package app

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestHoldDataDirOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hako.lock")
	first, err := holdDataDir(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := holdDataDir(path); !errors.Is(err, errDataDirInUse) {
		t.Fatalf("second hold: %v, want errDataDirInUse", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := holdDataDir(path)
	if err != nil {
		t.Fatalf("after the first let go: %v", err)
	}
	again.Close()
}
