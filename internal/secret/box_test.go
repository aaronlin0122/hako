package secret

import (
	"bytes"
	"errors"
	"testing"
)

func TestBox(t *testing.T) {
	dir := t.TempDir()
	box, err := OpenBox(dir)
	if err != nil {
		t.Fatal(err)
	}
	sealed := box.Seal([]byte("totp key"))
	if bytes.Contains(sealed, []byte("totp key")) {
		t.Fatal("sealed data holds the plain text")
	}
	// The same key is used after a restart.
	again, err := OpenBox(dir)
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := again.Open(sealed); err != nil || string(plain) != "totp key" {
		t.Fatalf("Open = %q, %v", plain, err)
	}
	other, _ := OpenBox(t.TempDir())
	if _, err := other.Open(sealed); !errors.Is(err, ErrOpen) {
		t.Fatalf("another key opened it: %v", err)
	}
	if _, err := again.Open([]byte("x")); !errors.Is(err, ErrOpen) {
		t.Fatalf("short data: %v", err)
	}
}
