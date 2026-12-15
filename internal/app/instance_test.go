package app

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestHoldFileOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hako.lock")
	first, err := holdFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := holdFile(path); !errors.Is(err, ErrDataDirInUse) {
		t.Fatalf("second hold: %v, want ErrDataDirInUse", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := holdFile(path)
	if err != nil {
		t.Fatalf("after the first let go: %v", err)
	}
	again.Close()
}
