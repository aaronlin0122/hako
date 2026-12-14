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
// computer, so a copied data folder does not reveal it either. For a backup
// to be restored on another computer, the key can also be sealed with a
// passphrase (Portable).
type Box struct {
	aead cipher.AEAD
	key  []byte
}

const (
	boxKeyFile = "secret.key"
	keyLen     = 32
)

// ErrOpen is returned for sealed data that is damaged or was sealed with
// another key.
var ErrOpen = errors.New("secret: cannot open sealed data")

// OpenBox loads the key in dir, making one the first time.
func OpenBox(dir string) (*Box, error) {
	path := filepath.Join(dir, boxKeyFile)
	key, err := readKey(path)
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, keyLen)
		rand.Read(key)
		if err = os.MkdirAll(dir, 0o700); err == nil {
			err = WriteKey(path, key)
		}
	}
	if err != nil {
		return nil, err
	}
	return newBox(key)
}

func newBox(key []byte) (*Box, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead, key: key}, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// readKey reads a key file as OpenBox stores it.
func readKey(path string) ([]byte, error) {
	stored, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	key, err := unprotect(stored)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if len(key) != keyLen {
		return nil, fmt.Errorf("read %s: wrong key length", path)
	}
	return key, nil
}

// KeyOpens reports whether the key file at path can be read on this
// computer: one from another computer, or from before Windows was
// reinstalled, cannot.
func KeyOpens(path string) bool {
	_, err := readKey(path)
	return err == nil
}

// WriteKey stores key at path, protected for this computer as OpenBox
// stores its own. The file is whole and on disk before it takes the name:
// hako cannot start without it.
func WriteKey(path string, key []byte) error {
	protected, err := protect(key)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".key-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(protected)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, 0o600)
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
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
