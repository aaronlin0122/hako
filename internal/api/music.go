package api

import (
	"context"
	"net/http"
	"path"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/music"
	"github.com/aaronlin0122/hako/internal/resources"
)

// AlbumCard is an album in the list.
type AlbumCard struct {
	ID         int64     `json:"id"`
	Title      string    `json:"title"`
	Artist     string    `json:"artist"`
	R18        bool      `json:"r18"`
	TrackCount int       `json:"trackCount"`
	CreatedAt  time.Time `json:"createdAt"`
}

// MusicTrack is a track of an album or a playlist.
type MusicTrack struct {
	ID         int64  `json:"id"`
	AlbumID    int64  `json:"albumId"`
	AlbumTitle string `json:"albumTitle"`
	Title      string `json:"title"`
	Path       string `json:"path" doc:"Relative to the album's folder, '/'-separated"`
	Disc       int    `json:"disc" doc:"0 when the file name gives none"`
	Number     int    `json:"number" doc:"0 when the file name gives none"`
	Size       int64  `json:"size"`
}

// AlbumDetail is an album with its tracks.
type AlbumDetail struct {
	AlbumCard
	Folder   string       `json:"folder" doc:"In the library, relative to its root; for the admin only"`
	Tracks   []MusicTrack `json:"tracks"`
	CanEdit  bool         `json:"canEdit"`
	Download bool         `json:"download" doc:"The viewer may save the files"`
}

// PlaylistCard is one of the viewer's playlists.
type PlaylistCard struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	TrackCount int       `json:"trackCount"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// PlaylistDetail is a playlist with its tracks.
type PlaylistDetail struct {
	PlaylistCard
	Tracks []MusicTrack `json:"tracks"`
}

func toAlbumCard(a *music.Album) AlbumCard {
	return AlbumCard{ID: a.ID, Title: a.Title, Artist: a.Artist, R18: a.R18, TrackCount: a.TrackCount, CreatedAt: a.CreatedAt}
}

func toMusicTracks(list []music.Track) []MusicTrack {
	out := make([]MusicTrack, len(list))
	for i, t := range list {
		out[i] = MusicTrack{ID: t.ID, AlbumID: t.AlbumID, AlbumTitle: t.AlbumTitle, Title: t.Title, Path: t.Path,
			Disc: t.Disc, Number: t.Number, Size: t.Size}
	}
	return out
}

func toPlaylist(p *music.Playlist) PlaylistDetail {
	return PlaylistDetail{PlaylistCard: PlaylistCard{ID: p.ID, Name: p.Name, TrackCount: p.TrackCount, UpdatedAt: p.UpdatedAt},
		Tracks: toMusicTracks(p.Tracks)}
}

type albumsOutput struct{ Body []AlbumCard }

type albumOutput struct{ Body AlbumDetail }

type updateAlbumInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Title  string `json:"title" minLength:"1" maxLength:"100"`
		Artist string `json:"artist" maxLength:"100"`
		R18    bool   `json:"r18"`
	}
}

type playlistsOutput struct{ Body []PlaylistCard }

type playlistOutput struct{ Body PlaylistDetail }

type createPlaylistInput struct {
	Body struct {
		Name string `json:"name" minLength:"1" maxLength:"50"`
	}
}

type setPlaylistInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Name   string  `json:"name" minLength:"1" maxLength:"50"`
		Tracks []int64 `json:"tracks" maxItems:"2000" doc:"Every track, in order"`
	}
}

type addToPlaylistInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Tracks []int64 `json:"tracks" minItems:"1" maxItems:"2000"`
	}
}

func (s *server) registerMusic() {
	user := huma.Middlewares{s.requireUser}
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"music"}

	huma.Register(s.api, huma.Operation{
		OperationID: "listAlbums",
		Method:      http.MethodGet,
		Path:        "/music/albums",
		Summary:     "Every album the viewer may play, newest first",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, _ *struct{}) (*albumsOutput, error) {
		list, err := s.deps.Music.Albums(ctx, currentUser(ctx))
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &albumsOutput{Body: make([]AlbumCard, len(list))}
		for i := range list {
			out.Body[i] = toAlbumCard(&list[i])
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "getAlbum",
		Method:      http.MethodGet,
		Path:        "/music/albums/{id}",
		Summary:     "An album with its tracks, as its folder holds them now",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *idInput) (*albumOutput, error) {
		u := currentUser(ctx)
		a, err := s.deps.Music.Album(ctx, u, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &albumOutput{Body: AlbumDetail{AlbumCard: toAlbumCard(a), Tracks: toMusicTracks(a.Tracks),
			CanEdit: u.Manages(), Download: u.Can(auth.KindMusic, auth.AccessDownload)}}
		if u.Manages() {
			out.Body.Folder = a.Folder
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "updateAlbum",
		Method:      http.MethodPut,
		Path:        "/music/albums/{id}",
		Summary:     "Change an album's title, artist and R18 mark",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *updateAlbumInput) (*albumOutput, error) {
		if _, err := s.deps.Music.Update(ctx, in.ID, music.Details{Title: in.Body.Title, Artist: in.Body.Artist,
			R18: in.Body.R18}); err != nil {
			return nil, toHTTP(err)
		}
		u := currentUser(ctx)
		a, err := s.deps.Music.Album(ctx, u, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &albumOutput{Body: AlbumDetail{AlbumCard: toAlbumCard(a), Tracks: toMusicTracks(a.Tracks), Folder: a.Folder,
			CanEdit: true, Download: true}}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "albumCover",
		Method:      http.MethodGet,
		Path:        "/music/albums/{id}/cover",
		Summary:     "The album's picture from its folder",
		Tags:        tags,
		Middlewares: user,
		Responses:   binaryResponse("image/jpeg"),
	}, func(ctx context.Context, in *idInput) (*huma.StreamResponse, error) {
		p, err := s.deps.Music.Cover(ctx, currentUser(ctx), in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		if p == "" {
			return nil, huma.Error404NotFound("no cover")
		}
		_, ct := resources.PreviewOf(p)
		return serveFile(p, ct, "private, no-cache"), nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "trackAudio",
		Method:      http.MethodGet,
		Path:        "/music/tracks/{id}/audio",
		Summary:     "Play a track, with Range support",
		Tags:        tags,
		Middlewares: user,
		Responses:   binaryResponse("audio/mpeg"),
	}, func(ctx context.Context, in *idInput) (*huma.StreamResponse, error) {
		p, _, err := s.deps.Music.TrackFile(ctx, currentUser(ctx), in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		_, ct := resources.PreviewOf(p)
		return serveFile(p, ct, "private, no-cache"), nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "downloadTrack",
		Method:      http.MethodGet,
		Path:        "/music/tracks/{id}/download",
		Summary:     "Save a track's file",
		Tags:        tags,
		Middlewares: user,
		Responses:   binaryResponse("application/octet-stream"),
	}, func(ctx context.Context, in *idInput) (*huma.StreamResponse, error) {
		u := currentUser(ctx)
		if !u.Can(auth.KindMusic, auth.AccessDownload) {
			return nil, toHTTP(music.ErrCannotListen)
		}
		p, t, err := s.deps.Music.TrackFile(ctx, u, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveDownload(p, path.Base(t.Path), func() {}), nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "listPlaylists",
		Method:      http.MethodGet,
		Path:        "/music/playlists",
		Summary:     "The viewer's playlists, the last changed first",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, _ *struct{}) (*playlistsOutput, error) {
		list, err := s.deps.Music.Playlists(ctx, currentUser(ctx))
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &playlistsOutput{Body: make([]PlaylistCard, len(list))}
		for i := range list {
			out.Body[i] = toPlaylist(&list[i]).PlaylistCard
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "createPlaylist",
		Method:        http.MethodPost,
		Path:          "/music/playlists",
		Summary:       "Start an empty playlist",
		Tags:          tags,
		DefaultStatus: http.StatusCreated,
		Middlewares:   user,
	}, func(ctx context.Context, in *createPlaylistInput) (*playlistOutput, error) {
		p, err := s.deps.Music.CreatePlaylist(ctx, currentUser(ctx), in.Body.Name)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &playlistOutput{Body: toPlaylist(p)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "getPlaylist",
		Method:      http.MethodGet,
		Path:        "/music/playlists/{id}",
		Summary:     "One of the viewer's playlists, with the tracks they may play",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *idInput) (*playlistOutput, error) {
		p, err := s.deps.Music.Playlist(ctx, currentUser(ctx), in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &playlistOutput{Body: toPlaylist(p)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "setPlaylist",
		Method:      http.MethodPut,
		Path:        "/music/playlists/{id}",
		Summary:     "Rename a playlist and set its tracks, in order",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *setPlaylistInput) (*playlistOutput, error) {
		p, err := s.deps.Music.SetPlaylist(ctx, currentUser(ctx), in.ID, in.Body.Name, in.Body.Tracks)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &playlistOutput{Body: toPlaylist(p)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "addToPlaylist",
		Method:      http.MethodPost,
		Path:        "/music/playlists/{id}/tracks",
		Summary:     "Put tracks at the end of a playlist",
		Tags:        tags,
		Middlewares: user,
	}, func(ctx context.Context, in *addToPlaylistInput) (*playlistOutput, error) {
		p, err := s.deps.Music.AddToPlaylist(ctx, currentUser(ctx), in.ID, in.Body.Tracks)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &playlistOutput{Body: toPlaylist(p)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "deletePlaylist",
		Method:        http.MethodDelete,
		Path:          "/music/playlists/{id}",
		Summary:       "Delete a playlist",
		Tags:          tags,
		DefaultStatus: http.StatusNoContent,
		Middlewares:   user,
	}, func(ctx context.Context, in *idInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Music.DeletePlaylist(ctx, currentUser(ctx), in.ID))
	})
}
