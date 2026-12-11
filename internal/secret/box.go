package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Box seals the few secrets the server must read back, such as a two-step
// verification key, which cannot be stored as hashes. Its key lives in a
// file next to the database, so a copy of the database alone reveals
// nothing; on Windows the file is further protected with DPAPI for this
// computer, so a copied data folder does not reveal it either.
type Box struct{ aead cipher.AEAD }

const boxKeyFile = "secret.key"

// ErrOpen is returned for sealed data that is damaged or was sealed with
// another key.
var ErrOpen = errors.New("secret: cannot open sealed data")

// OpenBox loads the key in dir, making one the first time.
func OpenBox(dir string) (*Box, error) {
	path := filepath.Join(dir, boxKeyFile)
	var key []byte
	stored, err := os.ReadFile(path)
	switch {
	case err == nil:
		if key, err = unprotect(stored); err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
	case errors.Is(err, os.ErrNotExist):
		key = make([]byte, 32)
		rand.Read(key)
		protected, err := protect(key)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, protected, 0o600); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("read %s: wrong key length", path)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Seal encrypts plain.
func (b *Box) Seal(plain []byte) []byte {
	nonce := make([]byte, b.aead.NonceSize())
	rand.Read(nonce)
	return b.aead.Seal(nonce, nonce, plain, nil)
}

// Open decrypts what Seal returned.
func (b *Box) Open(sealed []byte) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(sealed) < n {
		return nil, ErrOpen
	}
	plain, err := b.aead.Open(nil, sealed[:n], sealed[n:], nil)
	if err != nil {
		return nil, ErrOpen
	}
	return plain, nil
}
