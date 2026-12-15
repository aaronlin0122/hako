package publicnet

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/aaronlin0122/hako/internal/secret"
	"golang.org/x/crypto/acme/autocert"
)

// sealedCache keeps autocert's certificates and private keys in a folder,
// each file sealed with the box.
type sealedCache struct {
	dir autocert.DirCache
	box *secret.Box
}

func (c sealedCache) Get(ctx context.Context, name string) ([]byte, error) {
	data, err := c.dir.Get(ctx, name)
	if err != nil {
		return nil, err
	}
	plain, err := c.box.Open(data)
	if err != nil {
		// Sealed with a key this computer no longer has: a new
		// certificate is had as for none.
		return nil, autocert.ErrCacheMiss
	}
	return plain, nil
}

func (c sealedCache) Put(ctx context.Context, name string, data []byte) error {
	return c.dir.Put(ctx, name, c.box.Seal(data))
}

func (c sealedCache) Delete(ctx context.Context, name string) error {
	return c.dir.Delete(ctx, name)
}

// sealPlain seals the files that hako before 0.169 kept in the folder as
// they were, PEM that the box cannot open.
func (c sealedCache) sealPlain(ctx context.Context) error {
	entries, err := os.ReadDir(string(c.dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(string(c.dir), e.Name()))
		if err != nil {
			return err
		}
		if !bytes.HasPrefix(data, []byte("-----BEGIN ")) {
			continue
		}
		if _, err := c.box.Open(data); err == nil {
			continue
		}
		if err := c.Put(ctx, e.Name(), data); err != nil {
			return err
		}
	}
	return nil
}
