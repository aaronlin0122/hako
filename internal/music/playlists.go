package music

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/auth"
)

// Errors of playlists.
var (
	ErrPlaylistNotFound = apperr.New(apperr.NotFound, "playlist_not_found")
	ErrPlaylistName     = apperr.New(apperr.Invalid, "invalid_playlist_name")
	ErrPlaylistTooLong  = apperr.New(apperr.Invalid, "playlist_too_long").With("max", maxPlaylist)
)

// maxPlaylist is the most tracks a playlist holds.
const maxPlaylist = 2000

// Playlist is someone's own list of tracks, in their order.
type Playlist struct {
	ID         int64
	Name       string
	TrackCount int
	UpdatedAt  time.Time
	// Tracks, filled in by Playlist only, leave out what the owner may no
	// longer play.
	Tracks []Track
}

func playlistName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 50 {
		return "", ErrPlaylistName
	}
	return name, nil
}

// Playlists lists u's playlists, the last changed first.
func (s *Service) Playlists(ctx context.Context, u *auth.User) ([]Playlist, error) {
	if !u.Can(auth.KindMusic, auth.AccessView) {
		return nil, ErrCannotListen
	}
	rows, err := s.db.QueryContext(ctx, `SELECT p.id, p.name, p.updated_at,
		(SELECT COUNT(*) FROM playlist_tracks x JOIN tracks t ON t.id = x.track_id JOIN albums a ON a.id = t.album_id
			WHERE x.playlist_id = p.id AND (a.r18 = 0 OR ?))
		FROM playlists p WHERE p.user_id = ? ORDER BY p.updated_at DESC, p.id DESC`, u.SeesR18(), u.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Playlist
	for rows.Next() {
		var (
			p       Playlist
			updated int64
		)
		if err := rows.Scan(&p.ID, &p.Name, &updated, &p.TrackCount); err != nil {
			return nil, err
		}
		p.UpdatedAt = time.Unix(updated, 0)
		out = append(out, p)
	}
	return out, rows.Err()
}

// CreatePlaylist starts an empty playlist of u's.
func (s *Service) CreatePlaylist(ctx context.Context, u *auth.User, name string) (*Playlist, error) {
	if !u.Can(auth.KindMusic, auth.AccessView) {
		return nil, ErrCannotListen
	}
	name, err := playlistName(name)
	if err != nil {
		return nil, err
	}
	now := s.now().Unix()
	var id int64
	if err := s.db.QueryRowContext(ctx, `INSERT INTO playlists (user_id, name, created_at, updated_at) VALUES (?, ?, ?, ?)
		RETURNING id`, u.ID, name, now, now).Scan(&id); err != nil {
		return nil, err
	}
	return s.Playlist(ctx, u, id)
}

// own checks that playlist id is u's.
func (s *Service) own(ctx context.Context, u *auth.User, id int64) error {
	if !u.Can(auth.KindMusic, auth.AccessView) {
		return ErrCannotListen
	}
	var owner int64
	err := s.db.QueryRowContext(ctx, `SELECT user_id FROM playlists WHERE id = ?`, id).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) || err == nil && owner != u.ID {
		return ErrPlaylistNotFound
	}
	return err
}

// Playlist returns one of u's playlists with the tracks u may play.
func (s *Service) Playlist(ctx context.Context, u *auth.User, id int64) (*Playlist, error) {
	if err := s.own(ctx, u, id); err != nil {
		return nil, err
	}
	var (
		p       = Playlist{ID: id}
		updated int64
	)
	if err := s.db.QueryRowContext(ctx, `SELECT name, updated_at FROM playlists WHERE id = ?`, id).
		Scan(&p.Name, &updated); err != nil {
		return nil, err
	}
	p.UpdatedAt = time.Unix(updated, 0)
	tracks, err := s.tracks(ctx, `JOIN playlist_tracks x ON x.track_id = t.id
		WHERE x.playlist_id = ? AND (a.r18 = 0 OR ?) ORDER BY x.position`, id, u.SeesR18())
	if err != nil {
		return nil, err
	}
	p.Tracks, p.TrackCount = tracks, len(tracks)
	return &p, nil
}

// SetPlaylist renames u's playlist and makes its tracks these, in this
// order: taking away and reordering are this. Tracks u may not play are
// refused as not there; those already in it that u may no longer see (R18)
// stay, after these.
func (s *Service) SetPlaylist(ctx context.Context, u *auth.User, id int64, name string, tracks []int64) (*Playlist, error) {
	if err := s.own(ctx, u, id); err != nil {
		return nil, err
	}
	name, err := playlistName(name)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	hidden, err := hiddenTracks(ctx, tx, u, id)
	if err != nil {
		return nil, err
	}
	if len(tracks)+len(hidden) > maxPlaylist {
		return nil, ErrPlaylistTooLong
	}
	if _, err := tx.ExecContext(ctx, `UPDATE playlists SET name = ?, updated_at = ? WHERE id = ?`,
		name, s.now().Unix(), id); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM playlist_tracks WHERE playlist_id = ?`, id); err != nil {
		return nil, err
	}
	if err := insertTracks(ctx, tx, u, id, 0, tracks); err != nil {
		return nil, err
	}
	for i, track := range hidden {
		if _, err := tx.ExecContext(ctx, `INSERT INTO playlist_tracks (playlist_id, position, track_id) VALUES (?, ?, ?)`,
			id, len(tracks)+i, track); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Playlist(ctx, u, id)
}

// AddToPlaylist puts tracks at the end of u's playlist.
func (s *Service) AddToPlaylist(ctx context.Context, u *auth.User, id int64, tracks []int64) (*Playlist, error) {
	if err := s.own(ctx, u, id); err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var count, next int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(position) + 1, 0) FROM playlist_tracks
		WHERE playlist_id = ?`, id).Scan(&count, &next); err != nil {
		return nil, err
	}
	if count+len(tracks) > maxPlaylist {
		return nil, ErrPlaylistTooLong
	}
	if _, err := tx.ExecContext(ctx, `UPDATE playlists SET updated_at = ? WHERE id = ?`, s.now().Unix(), id); err != nil {
		return nil, err
	}
	if err := insertTracks(ctx, tx, u, id, next, tracks); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Playlist(ctx, u, id)
}

// hiddenTracks are the tracks of playlist id u may no longer see, in order.
func hiddenTracks(ctx context.Context, tx *sql.Tx, u *auth.User, id int64) ([]int64, error) {
	if u.SeesR18() {
		return nil, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT x.track_id FROM playlist_tracks x
		JOIN tracks t ON t.id = x.track_id JOIN albums a ON a.id = t.album_id
		WHERE x.playlist_id = ? AND a.r18 = 1 ORDER BY x.position`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var t int64
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// insertTracks puts tracks into playlist id from position from on; one u
// may not play is not there.
func insertTracks(ctx context.Context, tx *sql.Tx, u *auth.User, id int64, from int, tracks []int64) error {
	for i, track := range tracks {
		res, err := tx.ExecContext(ctx, `INSERT INTO playlist_tracks (playlist_id, position, track_id)
			SELECT ?, ?, t.id FROM tracks t JOIN albums a ON a.id = t.album_id WHERE t.id = ? AND (a.r18 = 0 OR ?)`,
			id, from+i, track, u.SeesR18())
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrTrackNotFound
		}
	}
	return nil
}

// DeletePlaylist deletes one of u's playlists.
func (s *Service) DeletePlaylist(ctx context.Context, u *auth.User, id int64) error {
	if err := s.own(ctx, u, id); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM playlists WHERE id = ?`, id)
	return err
}
