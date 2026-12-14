package secret

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
)

// A portable key is a Box's key sealed with a passphrase the admin chose:
// unlike secret.key, it can be opened on any computer by whoever knows the
// passphrase. It is stored in the database, so every backup carries it.

// ErrWrongPassphrase is returned for a passphrase that does not open a
// portable key.
var ErrWrongPassphrase = errors.New("secret: wrong passphrase")

var errBadPortable = errors.New("secret: damaged portable key")

// Limits on the Argon2id parameters read from a portable key, so a damaged
// one cannot ask for more memory or time than a hash ever takes.
const (
	maxPortableMemKiB = 1024 * 1024
	maxPortableTime   = 64
)

type portable struct {
	Salt    []byte `json:"salt"`
	Mem     uint32 `json:"m"`
	Time    uint32 `json:"t"`
	Threads uint8  `json:"p"`
	Sealed  []byte `json:"sealed"`
}

// aead derives the key that seals the box's key from passphrase.
func (p portable) aead(ctx context.Context, passphrase string) (cipher.AEAD, error) {
	if p.Mem == 0 || p.Mem > maxPortableMemKiB || p.Time == 0 || p.Time > maxPortableTime || p.Threads == 0 ||
		len(p.Salt) < argonSaltLen {
		return nil, errBadPortable
	}
	kek, err := idKey(ctx, []byte(passphrase), p.Salt, p.Time, p.Mem, p.Threads, keyLen)
	if err != nil {
		return nil, err
	}
	return newAEAD(kek)
}

// Portable returns the box's key sealed with passphrase.
func (b *Box) Portable(ctx context.Context, passphrase string) (string, error) {
	p := portable{Salt: make([]byte, argonSaltLen), Mem: argonMemoryKiB, Time: argonTime, Threads: argonThreads}
	rand.Read(p.Salt)
	aead, err := p.aead(ctx, passphrase)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	rand.Read(nonce)
	p.Sealed = aead.Seal(nonce, nonce, b.key, nil)
	data, err := json.Marshal(p)
	return string(data), err
}

// KeyFromPortable opens a portable key with passphrase, for WriteKey.
func KeyFromPortable(ctx context.Context, sealed, passphrase string) ([]byte, error) {
	var p portable
	if err := json.Unmarshal([]byte(sealed), &p); err != nil {
		return nil, errBadPortable
	}
	aead, err := p.aead(ctx, passphrase)
	if err != nil {
		return nil, err
	}
	n := aead.NonceSize()
	if len(p.Sealed) < n {
		return nil, errBadPortable
	}
	key, err := aead.Open(nil, p.Sealed[:n], p.Sealed[n:], nil)
	if err != nil {
		return nil, ErrWrongPassphrase
	}
	if len(key) != keyLen {
		return nil, errBadPortable
	}
	return key, nil
}
