// Package appearance keeps the site's look that the admin chooses for
// everyone: the accent colour. The web client holds the colours; the
// server stores only which one.
package appearance

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/aaronlin0122/hako/internal/apperr"
)

// Accents the admin can choose from, the default first.
var Accents = []string{"vermilion", "blue", "teal", "purple", "pink"}

const accentKey = "accent"

// ErrUnknownAccent is returned for an accent not in Accents.
var ErrUnknownAccent = apperr.New(apperr.Invalid, "unknown_accent")

// Service reads and changes the appearance.
type Service struct{ db *sql.DB }

// New returns a Service over db.
func New(db *sql.DB) *Service { return &Service{db: db} }

// Accent is the accent in force; the default when none was chosen or the
// stored one is no longer offered.
func (s *Service) Accent(ctx context.Context) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, accentKey).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !slices.Contains(Accents, v)) {
		return Accents[0], nil
	}
	return v, err
}

// SetAccent changes the accent for everyone.
func (s *Service) SetAccent(ctx context.Context, accent string) error {
	if !slices.Contains(Accents, accent) {
		return ErrUnknownAccent
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, accentKey, accent)
	return err
}
