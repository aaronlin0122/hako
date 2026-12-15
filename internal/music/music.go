// Package music is the music library: folders of the library tagged as
// albums where they are, their tracks played on the site, and each
// account's playlists.
//
// An album's tracks are read from its folder each time it is opened, so
// what was added or taken away in Explorer shows: a track keeps its id
// while its file stays where it is.
package music

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/library"
)

// Errors shown to the user.
var (
	ErrNotFound      = apperr.New(apperr.NotFound, "album_not_found")
	ErrTrackNotFound = apperr.New(apperr.NotFound, "track_not_found")
	ErrNoTracks      = apperr.New(apperr.Invalid, "album_no_tracks")
	ErrCannotListen  = apperr.New(apperr.Forbidden, "cannot_use_music")
	ErrInvalidTitle  = apperr.New(apperr.Invalid, "invalid_album_title")
)

// audio are the files that are tracks: what browsers play, and FLAC, which
// all but old ones do.
var audio = map[string]bool{".mp3": true, ".m4a": true, ".aac": true, ".flac": true, ".ogg": true, ".opus": true,
	".wav": true}

// IsAudio reports whether name is a track by its extension.
func IsAudio(name string) bool { return audio[strings.ToLower(filepath.Ext(name))] }

// Album is a folder of tracks.
type Album struct {
	ID         int64
	Title      string
	Artist     string
	R18        bool
	TrackCount int
	CreatedAt  time.Time
	// Folder is relative to the library's root, '/'-separated.
	Folder string
	// Tracks is filled in by Album only.
	Tracks []Track
}

// Track is one file of an album.
type Track struct {
	ID      int64
	AlbumID int64
	// Path is relative to the album's folder, '/'-separated.
	Path   string
	Title  string
	Disc   int
	Number int
	Size   int64
	// Album's title, for a track listed outside its album.
	AlbumTitle string
}

// Service reads and changes the music library.
type Service struct {
	db  *sql.DB
	lib *library.Service
	now func() time.Time
	// mu keeps one reading of an album's folder at a time.
	mu sync.Mutex
}

// NewService returns a Service.
func NewService(db *sql.DB, lib *library.Service) *Service {
	return &Service{db: db, lib: lib, now: time.Now}
}

func (s *Service) root(ctx context.Context) (string, error) {
	st, err := s.lib.Status(ctx)
	if err != nil {
		return "", err
	}
	if !st.Configured {
		return "", library.ErrNotSet
	}
	return st.Root, nil
}

func abs(root, rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }

// mayListen: the album is there for u to play, R18 or not.
func mayListen(u *auth.User, a *Album) error {
	if !u.Can(auth.KindMusic, auth.AccessView) {
		return ErrCannotListen
	}
	if a.R18 && !u.SeesR18() {
		return ErrNotFound
	}
	return nil
}

// leading is a track number and what follows it: "01 - ", "1. ", "03_".
var leading = regexp.MustCompile(`^(?:(\d{1,2})[-.])?(\d{1,3})\s*(?:[-._)]\s*|\s+)`)

// titleOf is a track's title and numbers from its file name: "2-03 Song.flac" is
// disc 2, track 3, "Song".
func titleOf(name string) (title string, disc, number int) {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if m := leading.FindStringSubmatch(base); m != nil && len(m[0]) < len(base) {
		disc, _ = strconv.Atoi(m[1])
		number, _ = strconv.Atoi(m[2])
		base = base[len(m[0]):]
	}
	return strings.TrimSpace(base), disc, number
}

type found struct {
	path string
	size int64
}

// scan lists the tracks in dir and the folders under it, '/'-separated
// from dir, skipping what hako and the system keep.
func scan(dir string) ([]found, error) {
	var out []found
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == dir {
				return err
			}
			return nil // a folder that cannot be read keeps its tracks away
		}
		if strings.HasPrefix(d.Name(), ".") && p != dir {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && IsAudio(d.Name()) {
			fi, err := d.Info()
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(dir, p)
			out = append(out, found{path: filepath.ToSlash(rel), size: fi.Size()})
		}
		return nil
	})
	return out, err
}

// Adopt makes the folder rel (relative to the root, '/'-separated) an
// album where it is, named after it. The caller checks the folder may
// become one.
func (s *Service) Adopt(ctx context.Context, rel string) (*Album, error) {
	root, err := s.root(ctx)
	if err != nil {
		return nil, err
	}
	tracks, err := scan(abs(root, rel))
	if err != nil {
		return nil, ErrNotFound
	}
	if len(tracks) == 0 {
		return nil, ErrNoTracks
	}
	title := []rune(strings.TrimSpace(path.Base(rel)))
	now := s.now().Unix()
	var id int64
	if err := s.db.QueryRowContext(ctx, `INSERT INTO albums (title, folder, created_at, updated_at) VALUES (?, ?, ?, ?)
		RETURNING id`, string(title[:min(len(title), maxTitle)]), rel, now, now).Scan(&id); err != nil {
		return nil, err
	}
	s.mu.Lock()
	err = s.sync(ctx, id, tracks)
	s.mu.Unlock()
	if err != nil {
		return nil, errors.Join(err, s.Remove(ctx, id))
	}
	return s.byID(ctx, id)
}

// maxTitle is the longest album title, in characters.
const maxTitle = 100

// sync makes the album's tracks those found. mu must be held.
func (s *Service) sync(ctx context.Context, id int64, tracks []found) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	have := map[string]bool{}
	rows, err := tx.QueryContext(ctx, `SELECT path FROM tracks WHERE album_id = ?`, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return err
		}
		have[p] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, t := range tracks {
		if have[t.path] {
			delete(have, t.path)
			if _, err := tx.ExecContext(ctx, `UPDATE tracks SET size_bytes = ? WHERE album_id = ? AND path = ?`,
				t.size, id, t.path); err != nil {
				return err
			}
			continue
		}
		title, disc, number := titleOf(path.Base(t.path))
		if _, err := tx.ExecContext(ctx, `INSERT INTO tracks (album_id, path, title, disc, number, size_bytes)
			VALUES (?, ?, ?, ?, ?, ?)`, id, t.path, title, disc, number, t.size); err != nil {
			return err
		}
	}
	for p := range have {
		if _, err := tx.ExecContext(ctx, `DELETE FROM tracks WHERE album_id = ? AND path = ?`, id, p); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Remove forgets an album, its files staying where they are.
func (s *Service) Remove(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM albums WHERE id = ?`, id)
	return err
}

const albumSelect = `SELECT a.id, a.title, a.artist, a.r18, a.folder, a.created_at,
	(SELECT COUNT(*) FROM tracks t WHERE t.album_id = a.id) FROM albums a`

func scanAlbum(r interface{ Scan(...any) error }) (*Album, error) {
	var (
		a       Album
		created int64
	)
	if err := r.Scan(&a.ID, &a.Title, &a.Artist, &a.R18, &a.Folder, &created, &a.TrackCount); err != nil {
		return nil, err
	}
	a.CreatedAt = time.Unix(created, 0)
	return &a, nil
}

func (s *Service) byID(ctx context.Context, id int64) (*Album, error) {
	a, err := scanAlbum(s.db.QueryRowContext(ctx, albumSelect+` WHERE a.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return a, err
}

// Albums lists the albums u may play, newest first.
func (s *Service) Albums(ctx context.Context, u *auth.User) ([]Album, error) {
	if !u.Can(auth.KindMusic, auth.AccessView) {
		return nil, ErrCannotListen
	}
	rows, err := s.db.QueryContext(ctx, albumSelect+` WHERE a.r18 = 0 OR ? ORDER BY a.created_at DESC, a.id DESC`,
		u.SeesR18())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Album
	for rows.Next() {
		a, err := scanAlbum(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

// Album returns an album with its tracks, read again from its folder.
func (s *Service) Album(ctx context.Context, u *auth.User, id int64) (*Album, error) {
	a, err := s.byID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := mayListen(u, a); err != nil {
		return nil, err
	}
	if root, err := s.root(ctx); err == nil {
		// A folder that is not there now (a drive unplugged) keeps the
		// tracks it had.
		if found, err := scan(abs(root, a.Folder)); err == nil {
			s.mu.Lock()
			err = s.sync(ctx, id, found)
			s.mu.Unlock()
			if err != nil {
				return nil, err
			}
		}
	}
	tracks, err := s.tracks(ctx, `WHERE t.album_id = ?`, id)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(tracks, func(x, y Track) int {
		if x.Disc != y.Disc {
			return x.Disc - y.Disc
		}
		if c := library.NaturalCompare(path.Dir(x.Path), path.Dir(y.Path)); c != 0 {
			return c
		}
		if x.Number != y.Number {
			return x.Number - y.Number
		}
		return library.NaturalCompare(x.Path, y.Path)
	})
	a.Tracks = tracks
	a.TrackCount = len(tracks)
	return a, nil
}

func (s *Service) tracks(ctx context.Context, where string, args ...any) ([]Track, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT t.id, t.album_id, t.path, t.title, t.disc, t.number, t.size_bytes, a.title
		FROM tracks t JOIN albums a ON a.id = t.album_id `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Track
	for rows.Next() {
		var t Track
		if err := rows.Scan(&t.ID, &t.AlbumID, &t.Path, &t.Title, &t.Disc, &t.Number, &t.Size, &t.AlbumTitle); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Details are what the admin changes of an album.
type Details struct {
	Title  string
	Artist string
	R18    bool
}

// Update changes an album's title, artist and R18 mark.
func (s *Service) Update(ctx context.Context, id int64, d Details) (*Album, error) {
	d.Title, d.Artist = strings.TrimSpace(d.Title), strings.TrimSpace(d.Artist)
	if d.Title == "" || utf8.RuneCountInString(d.Title) > maxTitle || utf8.RuneCountInString(d.Artist) > maxTitle {
		return nil, ErrInvalidTitle
	}
	res, err := s.db.ExecContext(ctx, `UPDATE albums SET title = ?, artist = ?, r18 = ?, updated_at = ? WHERE id = ?`,
		d.Title, d.Artist, d.R18, s.now().Unix(), id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.byID(ctx, id)
}

// TrackFile returns the file of a track u may play, and the track.
func (s *Service) TrackFile(ctx context.Context, u *auth.User, id int64) (string, *Track, error) {
	list, err := s.tracks(ctx, `WHERE t.id = ?`, id)
	if err != nil {
		return "", nil, err
	}
	if len(list) == 0 {
		return "", nil, ErrTrackNotFound
	}
	t := list[0]
	a, err := s.byID(ctx, t.AlbumID)
	if err != nil {
		return "", nil, err
	}
	if err := mayListen(u, a); err != nil {
		if errors.Is(err, ErrNotFound) {
			err = ErrTrackNotFound
		}
		return "", nil, err
	}
	root, err := s.root(ctx)
	if err != nil {
		return "", nil, err
	}
	p := abs(root, path.Join(a.Folder, t.Path))
	if _, err := os.Stat(p); err != nil {
		return "", nil, library.ErrFileMissing
	}
	return p, &t, nil
}

// covers are the names a folder's picture goes by, in the order they are looked for.
var covers = []string{"cover", "folder", "front", "album"}

var pictures = []string{".jpg", ".jpeg", ".png", ".webp"}

// Cover returns the picture of an album u may play: a cover, folder or
// front picture in its folder, or else the first picture there. "" for
// none.
func (s *Service) Cover(ctx context.Context, u *auth.User, id int64) (string, error) {
	a, err := s.byID(ctx, id)
	if err != nil {
		return "", err
	}
	if err := mayListen(u, a); err != nil {
		return "", err
	}
	root, err := s.root(ctx)
	if err != nil {
		return "", err
	}
	return coverIn(abs(root, a.Folder)), nil
}

func coverIn(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	first := ""
	for _, want := range covers {
		for _, e := range entries {
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if !e.Type().IsRegular() || !slices.Contains(pictures, ext) {
				continue
			}
			if strings.EqualFold(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())), want) {
				return filepath.Join(dir, e.Name())
			}
			if first == "" {
				first = filepath.Join(dir, e.Name())
			}
		}
	}
	return first
}
