package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/anime"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/share"
)

type shareEpisodeInput struct {
	Token  string `path:"token" maxLength:"64"`
	Cookie string `header:"Cookie"`
	ID     int64  `path:"id"`
}

type shareHLSInput struct {
	Token  string `path:"token" maxLength:"64"`
	Cookie string `header:"Cookie"`
	ID     int64  `path:"id"`
	Audio  int    `query:"audio" default:"-1" minimum:"-1" doc:"Audio stream index; -1 for the default"`
}

type shareHLSVariantInput struct {
	Token   string `path:"token" maxLength:"64"`
	Cookie  string `header:"Cookie"`
	ID      int64  `path:"id"`
	Variant string `path:"variant" pattern:"^(src|[0-9]{3,4})$"`
	Audio   int    `query:"audio" default:"-1" minimum:"-1"`
}

type shareHLSSegmentInput struct {
	Token   string `path:"token" maxLength:"64"`
	Cookie  string `header:"Cookie"`
	ID      int64  `path:"id"`
	Variant string `path:"variant" pattern:"^(src|[0-9]{3,4})$"`
	Segment string `path:"segment" pattern:"^[0-9]{1,5}\\.ts$" doc:"<n>.ts"`
	Audio   int    `query:"audio" default:"-1" minimum:"-1"`
}

type shareEpisodeFileInput struct {
	Token  string `path:"token" maxLength:"64"`
	Cookie string `header:"Cookie"`
	ID     int64  `path:"id"`
	Name   string `path:"name" maxLength:"255"`
}

type shareFontInput struct {
	Token  string `path:"token" maxLength:"64"`
	Cookie string `header:"Cookie"`
	Name   string `path:"name" maxLength:"80"`
}

// animeTitle names a work for the access log; empty when it is gone.
func (s *server) animeTitle(ctx context.Context, id int64) string {
	if w, err := s.deps.Anime.Work(ctx, id, 0); err == nil {
		return w.Title
	}
	return ""
}

// sharedWork returns the work an anime link opens, without anyone's
// progress. A removed work fails like any other dead link.
func (s *server) sharedWork(ctx context.Context, l *share.Link) (*anime.WorkDetail, error) {
	w, err := s.deps.Anime.Work(ctx, l.Target.ID, 0)
	if errors.Is(err, anime.ErrWorkNotFound) {
		return nil, share.ErrInvalid
	}
	return w, err
}

// sharedEpisode opens an anime link and checks the episode is of its work.
func (s *server) sharedEpisode(ctx context.Context, token, cookie string, episodeID int64) (*share.Link, error) {
	l, err := s.openLink(ctx, &shareTokenInput{Token: token, Cookie: cookie}, share.KindAnime)
	if err != nil {
		return nil, toHTTP(err)
	}
	work, err := s.deps.Anime.WorkOf(ctx, episodeID)
	if err != nil {
		return nil, toHTTP(err)
	}
	if work != l.Target.ID {
		return nil, toHTTP(anime.ErrEpisodeNotFound)
	}
	return l, nil
}

func (s *server) registerAnimeShares() {
	s.registerWorkShares(share.KindAnime, "/admin/anime/works/{id}/shares", "Anime", "work", s.animeTitle,
		anime.ErrWorkNotFound)

	// What follows needs no account: the link is the permission.
	public := []string{"public"}

	huma.Register(s.api, huma.Operation{
		OperationID: "shareAnimePlayback",
		Method:      http.MethodGet,
		Path:        "/s/{token}/anime/episodes/{id}/playback",
		Summary:     "How to play an episode through a share link",
		Tags:        public,
	}, func(ctx context.Context, in *shareEpisodeInput) (*playbackOutput, error) {
		if _, err := s.sharedEpisode(ctx, in.Token, in.Cookie, in.ID); err != nil {
			return nil, err
		}
		return s.playback(ctx, in.ID)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareAnimeVideo",
		Method:      http.MethodGet,
		Path:        "/s/{token}/anime/episodes/{id}/video",
		Summary:     "The episode's video file through a share link, with Range support: to play when the server has no ffmpeg, else only if the link lets its visitor save files",
		Tags:        public,
		Responses:   binaryResponse("video/mp4"),
	}, func(ctx context.Context, in *shareEpisodeInput) (*huma.StreamResponse, error) {
		l, err := s.sharedEpisode(ctx, in.Token, in.Cookie, in.ID)
		if err != nil {
			return nil, err
		}
		return s.video(ctx, in.ID, l.CanDownload)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareAnimeHLSMaster",
		Method:      http.MethodGet,
		Path:        "/s/{token}/anime/episodes/{id}/hls/master.m3u8",
		Summary:     "HLS master playlist through a share link",
		Tags:        public,
		Responses:   binaryResponse(playlistType),
	}, func(ctx context.Context, in *shareHLSInput) (*huma.StreamResponse, error) {
		if _, err := s.sharedEpisode(ctx, in.Token, in.Cookie, in.ID); err != nil {
			return nil, err
		}
		return s.hlsMaster(ctx, in.ID, in.Audio)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareAnimeHLSPlaylist",
		Method:      http.MethodGet,
		Path:        "/s/{token}/anime/episodes/{id}/hls/{variant}/index.m3u8",
		Summary:     "One rendition's segments through a share link",
		Tags:        public,
		Responses:   binaryResponse(playlistType),
	}, func(ctx context.Context, in *shareHLSVariantInput) (*huma.StreamResponse, error) {
		if _, err := s.sharedEpisode(ctx, in.Token, in.Cookie, in.ID); err != nil {
			return nil, err
		}
		return s.hlsPlaylist(ctx, in.ID, in.Variant, in.Audio)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareAnimeHLSSegment",
		Method:      http.MethodGet,
		Path:        "/s/{token}/anime/episodes/{id}/hls/{variant}/{segment}",
		Summary:     "One MPEG-TS segment through a share link",
		Tags:        public,
		Responses:   binaryResponse("video/mp2t"),
	}, func(ctx context.Context, in *shareHLSSegmentInput) (*huma.StreamResponse, error) {
		l, err := s.sharedEpisode(ctx, in.Token, in.Cookie, in.ID)
		if err != nil {
			return nil, err
		}
		// Someone watches through the link: an update waits for them as
		// for those signed in, whose saved progress says so.
		if s.deps.Presence != nil {
			s.deps.Presence.Touch(fmt.Sprintf("share:%d", l.ID))
		}
		return s.hlsSegment(ctx, in.ID, in.Variant, in.Segment, in.Audio)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareAnimeSubtitle",
		Method:      http.MethodGet,
		Path:        "/s/{token}/anime/episodes/{id}/subtitles/{name}",
		Summary:     "A subtitle as UTF-8 ASS through a share link",
		Tags:        public,
		Responses:   binaryResponse("text/x-ssa"),
	}, func(ctx context.Context, in *shareEpisodeFileInput) (*huma.StreamResponse, error) {
		if _, err := s.sharedEpisode(ctx, in.Token, in.Cookie, in.ID); err != nil {
			return nil, err
		}
		return s.subtitle(ctx, in.ID, in.Name)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareAnimeFont",
		Method:      http.MethodGet,
		Path:        "/s/{token}/anime/fonts/{name}",
		Summary:     "A font attached to a video, through a share link to an anime work",
		Tags:        public,
		Responses:   binaryResponse("font/ttf"),
	}, func(ctx context.Context, in *shareFontInput) (*huma.StreamResponse, error) {
		if _, err := s.openLink(ctx, &shareTokenInput{Token: in.Token, Cookie: in.Cookie}, share.KindAnime); err != nil {
			return nil, toHTTP(err)
		}
		return s.font(in.Name)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareAnimeThumbnail",
		Method:      http.MethodGet,
		Path:        "/s/{token}/anime/episodes/{id}/thumbnail",
		Summary:     "A still from the episode through a share link",
		Tags:        public,
		Responses:   binaryResponse("image/jpeg"),
	}, func(ctx context.Context, in *shareEpisodeInput) (*huma.StreamResponse, error) {
		if _, err := s.sharedEpisode(ctx, in.Token, in.Cookie, in.ID); err != nil {
			return nil, err
		}
		return s.thumbnail(ctx, in.ID)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareAnimeStoryboard",
		Method:      http.MethodGet,
		Path:        "/s/{token}/anime/episodes/{id}/storyboard/{name}",
		Summary:     "Scrubbing previews through a share link",
		Tags:        public,
		Responses:   binaryResponse("image/jpeg"),
	}, func(ctx context.Context, in *shareEpisodeFileInput) (*huma.StreamResponse, error) {
		if _, err := s.sharedEpisode(ctx, in.Token, in.Cookie, in.ID); err != nil {
			return nil, err
		}
		return s.storyboard(ctx, in.ID, in.Name)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareAnimeBackdrop",
		Method:      http.MethodGet,
		Path:        "/s/{token}/anime/backdrop",
		Summary:     "The work's backdrop image through a share link",
		Tags:        public,
		Responses:   binaryResponse("image/jpeg"),
	}, func(ctx context.Context, in *shareTokenInput) (*huma.StreamResponse, error) {
		l, err := s.openLink(ctx, in, share.KindAnime)
		if err != nil {
			return nil, toHTTP(err)
		}
		path, err := s.deps.Anime.BackdropFile(ctx, l.Target.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveFile(path, "image/jpeg", "private, no-cache"), nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareAnimeDownload",
		Method:      http.MethodGet,
		Path:        "/s/{token}/anime/episodes/{id}/download",
		Summary:     "Save an episode's video file through a share link that allows it",
		Tags:        public,
		Responses:   binaryResponse("application/octet-stream"),
	}, func(ctx context.Context, in *shareEpisodeInput) (*huma.StreamResponse, error) {
		l, err := s.sharedEpisode(ctx, in.Token, in.Cookie, in.ID)
		if err != nil {
			return nil, err
		}
		if !l.CanDownload {
			return nil, toHTTP(auth.ErrCannotDownload)
		}
		return s.downloadEpisode(ctx, in.ID, l)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareAnimeZip",
		Method:      http.MethodGet,
		Path:        "/s/{token}/anime/zip",
		Summary:     "Every episode of the work with its subtitle files in one ZIP, through a share link that allows it",
		Tags:        public,
		Responses:   binaryResponse("application/zip"),
	}, func(ctx context.Context, in *shareTokenInput) (*huma.StreamResponse, error) {
		l, err := s.openLink(ctx, in, share.KindAnime)
		if err != nil {
			return nil, toHTTP(err)
		}
		if !l.CanDownload {
			return nil, toHTTP(auth.ErrCannotDownload)
		}
		return s.zipWork(ctx, l.Target.ID, l)
	})
}
