package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/manga"
	"github.com/aaronlin0122/hako/internal/share"
)

type createMangaShareInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Expires     string `json:"expires" enum:"1d,7d,30d,never"`
		Password    string `json:"password,omitempty" minLength:"4" maxLength:"64" doc:"Left out for no password"`
		CanDownload bool   `json:"canDownload,omitempty" doc:"Let the visitor save the files too, not only read online"`
	}
}

type shareVolumeInput struct {
	Token    string `path:"token" maxLength:"64"`
	Cookie   string `header:"Cookie"`
	VolumeID int64  `path:"volumeId"`
}

type sharePageInput struct {
	Token    string `path:"token" maxLength:"64"`
	Cookie   string `header:"Cookie"`
	VolumeID int64  `path:"volumeId"`
	Page     int    `path:"page" minimum:"0"`
	V        int64  `query:"v" doc:"The volume's pageVersion"`
}

// mangaTitle names a series for the access log; empty when it is gone.
func (s *server) mangaTitle(ctx context.Context, id int64) string {
	if d, err := s.deps.Manga.Series(ctx, id, 0); err == nil {
		return d.Title
	}
	return ""
}

// sharedSeries returns the series a manga link opens, without anyone's
// progress. A removed series fails like any other dead link.
func (s *server) sharedSeries(ctx context.Context, l *share.Link) (*manga.Detail, error) {
	d, err := s.deps.Manga.Series(ctx, l.Target.ID, 0)
	if errors.Is(err, manga.ErrSeriesNotFound) {
		return nil, share.ErrInvalid
	}
	return d, err
}

// sharedVolume opens a manga link and checks the volume is of its series.
func (s *server) sharedVolume(ctx context.Context, token, cookie string, volumeID int64) (*share.Link, error) {
	l, err := s.openLink(ctx, &shareTokenInput{Token: token, Cookie: cookie}, share.KindManga)
	if err != nil {
		return nil, err
	}
	series, err := s.deps.Manga.SeriesOf(ctx, volumeID)
	if err != nil {
		return nil, err
	}
	if series != l.Target.ID {
		return nil, manga.ErrVolumeNotFound
	}
	return l, nil
}

func (s *server) registerMangaShares() {
	admin := huma.Middlewares{s.requireAdmin}

	huma.Register(s.api, huma.Operation{
		OperationID: "listMangaShares",
		Method:      http.MethodGet,
		Path:        "/admin/manga/{id}/shares",
		Summary:     "Live share links to a series",
		Tags:        []string{"admin"},
		Middlewares: admin,
	}, func(ctx context.Context, in *idInput) (*sharesOutput, error) {
		links, err := s.deps.Shares.List(ctx, &share.Target{Kind: share.KindManga, ID: in.ID})
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &sharesOutput{Body: make([]ShareLink, 0, len(links))}
		for i := range links {
			out.Body = append(out.Body, toShareLink(&links[i], true))
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "createMangaShare",
		Method:        http.MethodPost,
		Path:          "/admin/manga/{id}/shares",
		Summary:       "Make a share link that opens this series without an account",
		Tags:          []string{"admin"},
		Middlewares:   admin,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createMangaShareInput) (*createShareOutput, error) {
		title := s.mangaTitle(ctx, in.ID)
		if title == "" {
			return nil, toHTTP(manga.ErrSeriesNotFound)
		}
		token, l, err := s.deps.Shares.Create(ctx, currentUser(ctx).ID, share.Target{Kind: share.KindManga, ID: in.ID},
			in.Body.Expires, in.Body.Password, in.Body.CanDownload)
		if err != nil {
			return nil, toHTTP(err)
		}
		s.record(ctx, activity.ShareCreated, title)
		out := &createShareOutput{}
		out.Body.Token, out.Body.Link = token, toShareLink(l, true)
		return out, nil
	})

	// What follows needs no account: the link is the permission.
	public := []string{"public"}

	huma.Register(s.api, huma.Operation{
		OperationID: "shareMangaVolume",
		Method:      http.MethodGet,
		Path:        "/s/{token}/manga/volumes/{volumeId}",
		Summary:     "A volume to read through a share link",
		Tags:        public,
	}, func(ctx context.Context, in *shareVolumeInput) (*mangaReaderOutput, error) {
		l, err := s.sharedVolume(ctx, in.Token, in.Cookie, in.VolumeID)
		if err != nil {
			return nil, toHTTP(err)
		}
		r, err := s.deps.Manga.Volume(ctx, in.VolumeID, 0)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &mangaReaderOutput{Body: toMangaReader(r, l.CanDownload)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareMangaPage",
		Method:      http.MethodGet,
		Path:        "/s/{token}/manga/volumes/{volumeId}/pages/{page}",
		Summary:     "A page of a volume through a share link, made smaller to read online",
		Tags:        public,
		Responses:   binaryResponse("image/jpeg"),
	}, func(ctx context.Context, in *sharePageInput) (*huma.StreamResponse, error) {
		if _, err := s.sharedVolume(ctx, in.Token, in.Cookie, in.VolumeID); err != nil {
			return nil, toHTTP(err)
		}
		path, err := s.deps.Manga.PageFile(ctx, in.VolumeID, in.Page)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveFile(path, "image/jpeg", "private, no-cache"), nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareMangaDownload",
		Method:      http.MethodGet,
		Path:        "/s/{token}/manga/volumes/{volumeId}/download",
		Summary:     "Save a volume through a share link that allows it",
		Tags:        public,
		Responses:   binaryResponse("application/octet-stream"),
	}, func(ctx context.Context, in *shareVolumeInput) (*huma.StreamResponse, error) {
		l, err := s.sharedVolume(ctx, in.Token, in.Cookie, in.VolumeID)
		if err != nil {
			return nil, toHTTP(err)
		}
		if !l.CanDownload {
			return nil, toHTTP(auth.ErrCannotDownload)
		}
		return s.downloadVolume(ctx, in.VolumeID, l)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "shareMangaZip",
		Method:      http.MethodGet,
		Path:        "/s/{token}/manga/zip",
		Summary:     "Every volume of the series in one ZIP, through a share link that allows it",
		Tags:        public,
		Responses:   binaryResponse("application/zip"),
	}, func(ctx context.Context, in *shareTokenInput) (*huma.StreamResponse, error) {
		l, err := s.openLink(ctx, in, share.KindManga)
		if err != nil {
			return nil, toHTTP(err)
		}
		if !l.CanDownload {
			return nil, toHTTP(auth.ErrCannotDownload)
		}
		return s.zipSeries(ctx, l.Target.ID, l)
	})
}
