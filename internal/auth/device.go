package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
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
// not stored: nothing to look up, and nothing to forge without the key. It
// holds a mark of the password it was given under, so a new password, or a
// reset, leaves the browsers that knew the old one strangers again.
func (s *Service) DeviceToken(ctx context.Context, userID int64) (string, error) {
	var hash string
	if err := s.db.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = ?`, userID).Scan(&hash); err != nil {
		return "", err
	}
	plain := fmt.Appendf(nil, "device:%d:%d:%s", userID, s.now().Unix(), passwordMark(hash))
	return base64.RawURLEncoding.EncodeToString(s.box.Seal(plain)), nil
}

// passwordMark stands for a password hash in a device token.
func passwordMark(hash string) string {
	sum := sha256.Sum256([]byte(hash))
	return hex.EncodeToString(sum[:8])
}

// deviceUser is the user a device token was issued to and the mark of
// their password then, or 0 when it is not one, or too old.
func (s *Service) deviceUser(token string) (int64, string) {
	if token == "" || len(token) > 256 {
		return 0, ""
	}
	sealed, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return 0, ""
	}
	plain, err := s.box.Open(sealed)
	if err != nil {
		return 0, ""
	}
	var id, issued int64
	var mark string
	if n, err := fmt.Sscanf(string(plain), "device:%d:%d:%s", &id, &issued, &mark); err != nil || n != 3 {
		return 0, ""
	}
	if s.now().Sub(time.Unix(issued, 0)) > deviceLife {
		return 0, ""
	}
	return id, mark
}

// knownDevice reports whether c is a browser the account named username
// was signed in on.
func (s *Service) knownDevice(ctx context.Context, c Client, username string) (bool, error) {
	id, mark := s.deviceUser(c.Device)
	if id == 0 {
		return false, nil
	}
	var name, hash string
	err := s.db.QueryRowContext(ctx, `SELECT username, password_hash FROM users WHERE id = ?`, id).Scan(&name, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && name == username && mark == passwordMark(hash), err
}
