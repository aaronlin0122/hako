package auth

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
)

// deviceLife is how long a browser is known after its user last signed in
// on it.
const deviceLife = 400 * 24 * time.Hour

// DeviceToken is what a browser keeps once userID has signed in on it.
// Wrong passwords typed elsewhere lock the account only briefly, but a
// stranger can keep doing it; a browser that carries this signs in as that
// user regardless, as long as its own address is not locked. It is sealed,
// not stored: nothing to look up, and nothing to forge without the key.
func (s *Service) DeviceToken(userID int64) string {
	return base64.RawURLEncoding.EncodeToString(s.box.Seal(fmt.Appendf(nil, "device:%d:%d", userID, s.now().Unix())))
}

// deviceUser is the user a device token was issued to, or 0 when it is
// not one, or too old.
func (s *Service) deviceUser(token string) int64 {
	if token == "" || len(token) > 256 {
		return 0
	}
	sealed, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return 0
	}
	plain, err := s.box.Open(sealed)
	if err != nil {
		return 0
	}
	var id, issued int64
	if n, err := fmt.Sscanf(string(plain), "device:%d:%d", &id, &issued); err != nil || n != 2 {
		return 0
	}
	if s.now().Sub(time.Unix(issued, 0)) > deviceLife {
		return 0
	}
	return id
}

// knownDevice reports whether c is a browser the account named username
// was signed in on.
func (s *Service) knownDevice(ctx context.Context, c Client, username string) (bool, error) {
	id := s.deviceUser(c.Device)
	if id == 0 {
		return false, nil
	}
	var name string
	err := s.db.QueryRowContext(ctx, `SELECT username FROM users WHERE id = ?`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && name == username, err
}
