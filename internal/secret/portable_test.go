package secret

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A key sealed with a passphrase opens elsewhere with it, and only with it.
func TestPortable(t *testing.T) {
	ctx := context.Background()
	box, err := OpenBox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sealed := box.Seal([]byte("totp key"))
	portable, err := box.Portable(ctx, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := KeyFromPortable(ctx, portable, "wrong horse battery"); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("wrong passphrase: %v", err)
	}
	if _, err := KeyFromPortable(ctx, `{"m":4294967295,"t":1,"p":1}`, "x"); !errors.Is(err, errBadPortable) {
		t.Fatalf("damaged: %v", err)
	}
	key, err := KeyFromPortable(ctx, portable, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	// Written for this computer, it is the same box.
	dir := t.TempDir()
	if err := WriteKey(filepath.Join(dir, boxKeyFile), key); err != nil {
		t.Fatal(err)
	}
	if !KeyOpens(filepath.Join(dir, boxKeyFile)) {
		t.Fatal("written key does not open")
	}
	again, err := OpenBox(dir)
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := again.Open(sealed); err != nil || string(plain) != "totp key" {
		t.Fatalf("Open = %q, %v", plain, err)
	}
	// A key file this computer cannot read.
	bad := filepath.Join(dir, "other.key")
	os.WriteFile(bad, []byte("sealed elsewhere"), 0o600)
	if KeyOpens(bad) || KeyOpens(filepath.Join(dir, "missing.key")) {
		t.Fatal("unreadable key opens")
	}
}
