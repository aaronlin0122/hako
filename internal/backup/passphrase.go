package backup

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"path/filepath"
	"unicode/utf8"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/secret"
)

// secret.key is sealed for this computer only, so a copy restored after
// Windows is reinstalled, or on another computer, could not open it. With a
// backup passphrase set, the database also holds the key sealed with it, so
// every copy can be restored anywhere by whoever knows the passphrase.

// passphraseSetting holds the secret key sealed with the backup passphrase.
const passphraseSetting = "backup_key"

const (
	minPassphraseRunes = 12
	maxPassphraseRunes = 256
)

// pendingKeyFile, in the data folder, holds the key of a copy made on
// another computer, written for this one, until the restore puts it in place.
const pendingKeyFile = "restore-pending.key"

// Errors a person can act on.
var (
	ErrPassphraseTooShort = apperr.New(apperr.Invalid, "backup_passphrase_too_short").With("min", minPassphraseRunes)
	ErrPassphraseTooLong  = apperr.New(apperr.Invalid, "backup_passphrase_too_long").With("max", maxPassphraseRunes)
	// ErrPassphraseNeeded: the copy's key does not open here; its backup
	// passphrase does.
	ErrPassphraseNeeded = apperr.New(apperr.Invalid, "backup_passphrase_needed")
	ErrPassphraseWrong  = apperr.New(apperr.Invalid, "backup_passphrase_wrong")
	// ErrKeyElsewhere: the copy's key does not open here, and it was made
	// before a backup passphrase was set.
	ErrKeyElsewhere = apperr.New(apperr.Conflict, "backup_key_elsewhere")
)

// SetPassphrase stores the secret key sealed with passphrase, so that the
// copies made from now on can be restored on another computer; an empty
// passphrase removes it.
func (s *Service) SetPassphrase(ctx context.Context, passphrase string) error {
	if passphrase == "" {
		_, err := s.opts.DB.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, passphraseSetting)
		return err
	}
	switch n := utf8.RuneCountInString(passphrase); {
	case n < minPassphraseRunes:
		return ErrPassphraseTooShort
	case n > maxPassphraseRunes:
		return ErrPassphraseTooLong
	}
	sealed, err := s.opts.Box.Portable(ctx, passphrase)
	if err != nil {
		return err
	}
	_, err = s.opts.DB.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, passphraseSetting, sealed)
	return err
}

func (s *Service) hasPassphrase(ctx context.Context) bool {
	var n int
	err := s.opts.DB.QueryRowContext(ctx, `SELECT count(*) FROM settings WHERE key = ?`, passphraseSetting).Scan(&n)
	return err == nil && n > 0
}

// keyFor returns the secret key of the copy in from, written for this
// computer, when its own key file cannot be opened here: it comes from the
// key sealed with the backup passphrase in the copy's database. It returns
// nil when the key file opens, or the copy has none.
func keyFor(ctx context.Context, from, passphrase string) ([]byte, error) {
	path := filepath.Join(from, secretFile)
	if !exists(path) || secret.KeyOpens(path) {
		return nil, nil
	}
	sealed, err := copySetting(ctx, filepath.Join(from, dbFile), passphraseSetting)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrKeyElsewhere
	}
	if err != nil {
		return nil, err
	}
	if passphrase == "" {
		return nil, ErrPassphraseNeeded
	}
	key, err := secret.KeyFromPortable(ctx, sealed, passphrase)
	if errors.Is(err, secret.ErrWrongPassphrase) {
		return nil, ErrPassphraseWrong
	}
	return key, err
}

// copySetting reads a setting from the database of a copy.
func copySetting(ctx context.Context, path, key string) (string, error) {
	conn, err := sql.Open("sqlite", db.URI(path, url.Values{"mode": {"ro"}}))
	if err != nil {
		return "", err
	}
	defer conn.Close()
	var value string
	err = conn.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	return value, err
}
