package files

import (
	"context"
	"os"
	"path"

	"github.com/aaronlin0122/hako/internal/apperr"
)

// Errors of a friend's own folder.
var (
	// ErrNoFolder: only friends who may upload have a folder.
	ErrNoFolder       = apperr.New(apperr.Forbidden, "no_own_folder")
	ErrCannotOrganize = apperr.New(apperr.Forbidden, "cannot_organize")
	ErrCannotTrash    = apperr.New(apperr.Forbidden, "cannot_trash")
)

// Scope is the part of the library someone sees as theirs: all of it for
// the admin (""), a friend's own folder for them. Paths from and to them
// are relative to it.
type Scope string

// In is rel, relative to the scope, relative to the root instead.
func (sc Scope) In(rel string) (string, error) {
	rel, err := clean(rel)
	if err != nil {
		return "", err
	}
	return path.Join(string(sc), rel), nil
}

// Out is p, relative to the root and in the scope, relative to the scope.
func (sc Scope) Out(p string) string {
	if sc == "" {
		return p
	}
	if len(p) <= len(sc) {
		return ""
	}
	return p[len(sc)+1:]
}

// Make makes the scope's folder if it is not there yet.
func (s *Service) Make(ctx context.Context, sc Scope) error {
	root, err := s.root(ctx)
	if err != nil {
		return err
	}
	return os.MkdirAll(abs(root, string(sc)), 0o755)
}
