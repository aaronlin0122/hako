package api

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/manga"
	"github.com/aaronlin0122/hako/internal/share"
)

// MangaCard is a series as a tile shows it.
type MangaCard struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	Authors      string `json:"authors"`
	HasCover     bool   `json:"hasCover"`
	ImageVersion int64  `json:"imageVersion" doc:"Changes with the cover; its URL carries it as v"`
	Volumes      int    `json:"volumes" doc:"Volumes ready to read"`
	R18          bool   `json:"r18"`
	AddedAt      int64  `json:"addedAt" doc:"Unix time its latest readable volume came in"`
}

func toMangaCard(c manga.Card) MangaCard {
	return MangaCard{ID: c.ID, Title: c.Title, Authors: c.Authors, HasCover: c.HasCover, ImageVersion: c.CoverAt,
		Volumes: c.Volumes, R18: c.R18, AddedAt: c.AddedAt}
}

// MangaShelfItem is a series on the shelf with the user's way through it.
type MangaShelfItem struct {
	MangaCard
	Read    int  `json:"read" doc:"Volumes the user has finished"`
	Started bool `json:"started"`
}

// VolumeRef names a volume briefly.
type VolumeRef struct {
	ID     int64   `json:"id"`
	Number float64 `json:"number" doc:"0 when its name gives none"`
	Name   string  `json:"name" doc:"The file's or folder's name"`
}

func toVolumeRef(v manga.VolumeRef) VolumeRef {
	return VolumeRef{ID: v.ID, Number: v.Number, Name: v.Name}
}

func toVolumeRefPtr(v *manga.VolumeRef) *VolumeRef {
	if v == nil {
		return nil
	}
	r := toVolumeRef(*v)
	return &r
}

// ReadingItem is a place to pick up reading.
type ReadingItem struct {
	Series MangaCard `json:"series"`
	Volume VolumeRef `json:"volume"`
	Page   int       `json:"page" doc:"Where to open it, from 0"`
	Pages  int       `json:"pages"`
}

func toReadingItem(c manga.ContinueItem) ReadingItem {
	return ReadingItem{Series: toMangaCard(c.Series), Volume: toVolumeRef(c.Volume), Page: c.Page, Pages: c.Pages}
}

type mangaHomeOutput struct {
	Body struct {
		Continue []ReadingItem    `json:"continue"`
		Series   []MangaShelfItem `json:"series" doc:"Latest added to first"`
	}
}

// MangaVolume is a volume with the user's progress in it.
type MangaVolume struct {
	VolumeRef
	Format    string `json:"format" enum:"zip,rar,7z,folder,pdf,epub"`
	SizeBytes int64  `json:"sizeBytes"`
	Pages     int    `json:"pages"`
	View      string `json:"view" enum:"pending,ready,failed" doc:"Whether its pages are made to read online"`
	ViewError string `json:"viewError" doc:"Why its pages could not be made: an error code"`
	Page      int    `json:"page"`
	Started   bool   `json:"started"`
	Finished  bool   `json:"finished"`
}

// MangaDetail is the series page.
type MangaDetail struct {
	MangaCard
	OriginalTitle string        `json:"originalTitle"`
	Summary       string        `json:"summary"`
	Date          string        `json:"date" doc:"YYYY-MM-DD it began, or empty"`
	TotalVolumes  int           `json:"totalVolumes" doc:"Volumes Bangumi lists, 0 if unknown"`
	Volumes       []MangaVolume `json:"volumes"`
	Next          *ReadingItem  `json:"next,omitempty" doc:"Where the read button opens"`
	CanDownload   bool          `json:"canDownload"`
}

type mangaOutput struct {
	Body MangaDetail
}

// MangaPage is a page's size in pixels.
type MangaPage struct {
	W int `json:"w"`
	H int `json:"h"`
}

// MangaReader is what the reader needs of a volume.
type MangaReader struct {
	VolumeRef
	MangaID     int64       `json:"mangaId"`
	Title       string      `json:"title" doc:"The series' title"`
	PageVersion int64       `json:"pageVersion" doc:"Changes when the pages are made again; page URLs carry it as v"`
	Pages       []MangaPage `json:"pages"`
	Page        int         `json:"page" doc:"Where the user left off, from 0"`
	Finished    bool        `json:"finished"`
	Prev        *VolumeRef  `json:"prev,omitempty"`
	Next        *VolumeRef  `json:"next,omitempty"`
	CanDownload bool        `json:"canDownload"`
}

type mangaReaderOutput struct {
	Body MangaReader
}

type pageInput struct {
	ID   int64 `path:"id"`
	Page int   `path:"page" minimum:"0"`
	V    int64 `query:"v" doc:"The volume's pageVersion"`
}

type readProgressInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Page     int  `json:"page" minimum:"0"`
		Finished bool `json:"finished,omitempty" doc:"The user went past the last page"`
	}
}

type readInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Read bool `json:"read"`
	}
}

// requireReader lets through users who may read manga. A series marked
// R18, or one of its volumes, is not found for those who may not see it.
func (s *server) requireReader(ctx huma.Context, next func(huma.Context)) {
	s.requireUser(ctx, func(ctx huma.Context) {
		u := currentUser(ctx.Context())
		if u == nil || !u.Can(auth.KindManga, auth.AccessView) {
			s.writeErr(ctx, errCannotRead)
			return
		}
		if !u.SeesR18() {
			if err := s.hideMangaR18(ctx); err != nil {
				s.writeErr(ctx, err)
				return
			}
		}
		next(ctx)
	})
}

func (s *server) hideMangaR18(ctx huma.Context) *apperr.Error {
	path := ctx.Operation().Path
	series := strings.HasPrefix(path, "/manga/series/{id}")
	if !series && !strings.HasPrefix(path, "/manga/volumes/{id}") {
		return nil
	}
	id, err := strconv.ParseInt(ctx.Param("id"), 10, 64)
	if err != nil {
		return nil // huma refuses it
	}
	var r18 bool
	if series {
		r18, err = s.deps.Manga.R18(ctx.Context(), id, 0)
	} else {
		r18, err = s.deps.Manga.R18(ctx.Context(), 0, id)
	}
	switch {
	case err != nil:
		slog.Error("check R18", "err", err)
		return apperr.ErrInternal
	case r18 && series:
		return manga.ErrSeriesNotFound
	case r18:
		return manga.ErrVolumeNotFound
	}
	return nil
}

func (s *server) registerManga() {
	reader := huma.Middlewares{s.requireReader}
	tags := []string{"manga"}

	huma.Register(s.api, huma.Operation{
		OperationID: "mangaHome",
		Method:      http.MethodGet,
		Path:        "/manga/home",
		Summary:     "Continue reading and every series",
		Tags:        tags,
		Middlewares: reader,
	}, func(ctx context.Context, _ *struct{}) (*mangaHomeOutput, error) {
		u := currentUser(ctx)
		h, err := s.deps.Manga.Home(ctx, u.ID, u.SeesR18())
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &mangaHomeOutput{}
		out.Body.Continue = make([]ReadingItem, 0, len(h.Continue))
		for _, c := range h.Continue {
			out.Body.Continue = append(out.Body.Continue, toReadingItem(c))
		}
		out.Body.Series = make([]MangaShelfItem, 0, len(h.Series))
		for _, it := range h.Series {
			out.Body.Series = append(out.Body.Series, MangaShelfItem{MangaCard: toMangaCard(it.Card), Read: it.Read, Started: it.Started})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "mangaSeries",
		Method:      http.MethodGet,
		Path:        "/manga/series/{id}",
		Summary:     "A series with its volumes and the user's progress",
		Tags:        tags,
		Middlewares: reader,
	}, func(ctx context.Context, in *idInput) (*mangaOutput, error) {
		d, err := s.deps.Manga.Series(ctx, in.ID, currentUser(ctx).ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &mangaOutput{Body: toMangaDetail(d, currentUser(ctx).Can(auth.KindManga, auth.AccessDownload))}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "mangaCover",
		Method:      http.MethodGet,
		Path:        "/manga/series/{id}/cover",
		Summary:     "The series' cover",
		Tags:        tags,
		Middlewares: reader,
		Responses:   binaryResponse("image/jpeg"),
	}, func(ctx context.Context, in *imageInput) (*huma.StreamResponse, error) {
		path, err := s.deps.Manga.CoverFile(ctx, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveFile(path, "image/jpeg", imageCache), nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "mangaVolume",
		Method:      http.MethodGet,
		Path:        "/manga/volumes/{id}",
		Summary:     "A volume to read: its pages' sizes and where the user left off",
		Tags:        tags,
		Middlewares: reader,
	}, func(ctx context.Context, in *idInput) (*mangaReaderOutput, error) {
		r, err := s.deps.Manga.Volume(ctx, in.ID, currentUser(ctx).ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &mangaReaderOutput{Body: toMangaReader(r, currentUser(ctx).Can(auth.KindManga, auth.AccessDownload))}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "mangaPage",
		Method:      http.MethodGet,
		Path:        "/manga/volumes/{id}/pages/{page}",
		Summary:     "A page of the volume, made smaller to read online",
		Tags:        tags,
		Middlewares: reader,
		Responses:   binaryResponse("image/jpeg"),
	}, func(ctx context.Context, in *pageInput) (*huma.StreamResponse, error) {
		path, err := s.deps.Manga.PageFile(ctx, in.ID, in.Page)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveFile(path, "image/jpeg", imageCache), nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "saveReadProgress",
		Method:        http.MethodPut,
		Path:          "/manga/volumes/{id}/progress",
		Summary:       "Record the page the user has open",
		Tags:          tags,
		Middlewares:   reader,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *readProgressInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Manga.SaveProgress(ctx, currentUser(ctx).ID, in.ID, in.Body.Page, in.Body.Finished))
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "hideFromContinueReading",
		Method:        http.MethodPost,
		Path:          "/manga/series/{id}/hide-from-continue",
		Summary:       "Take a series out of continue reading until it is read again",
		Tags:          tags,
		Middlewares:   reader,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *idInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Manga.HideFromContinue(ctx, currentUser(ctx).ID, in.ID))
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "setVolumeRead",
		Method:        http.MethodPut,
		Path:          "/manga/volumes/{id}/read",
		Summary:       "Mark a volume read or unread",
		Tags:          tags,
		Middlewares:   reader,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *readInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Manga.SetRead(ctx, currentUser(ctx).ID, in.ID, in.Body.Read))
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "downloadVolume",
		Method:      http.MethodGet,
		Path:        "/manga/volumes/{id}/download",
		Summary:     "Save the volume's file as it is, or a folder volume as a ZIP, for those who may download manga",
		Tags:        tags,
		Middlewares: reader,
		Responses:   binaryResponse("application/octet-stream"),
	}, func(ctx context.Context, in *idInput) (*huma.StreamResponse, error) {
		if !currentUser(ctx).Can(auth.KindManga, auth.AccessDownload) {
			return nil, toHTTP(auth.ErrCannotDownload)
		}
		return s.downloadVolume(ctx, in.ID, nil)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "zipManga",
		Method:      http.MethodGet,
		Path:        "/manga/series/{id}/zip",
		Summary:     "Save every volume of the series as one ZIP, for those who may download manga",
		Tags:        tags,
		Middlewares: reader,
		Responses:   binaryResponse("application/zip"),
	}, func(ctx context.Context, in *idInput) (*huma.StreamResponse, error) {
		if !currentUser(ctx).Can(auth.KindManga, auth.AccessDownload) {
			return nil, toHTTP(auth.ErrCannotDownload)
		}
		return s.zipSeries(ctx, in.ID, nil)
	})
}

func toMangaDetail(d *manga.Detail, canDownload bool) MangaDetail {
	out := MangaDetail{
		MangaCard: toMangaCard(d.Card), OriginalTitle: d.OriginalTitle, Summary: d.Summary, Date: d.Date,
		TotalVolumes: d.TotalVolumes, Volumes: make([]MangaVolume, 0, len(d.Volumes)), CanDownload: canDownload,
	}
	for _, v := range d.Volumes {
		out.Volumes = append(out.Volumes, MangaVolume{
			VolumeRef: toVolumeRef(v.VolumeRef), Format: string(v.Format), SizeBytes: v.Size, Pages: v.Pages,
			View: v.View, ViewError: v.ViewError, Page: v.Page, Started: v.Started, Finished: v.Finished,
		})
	}
	if d.Next != nil {
		n := toReadingItem(*d.Next)
		out.Next = &n
	}
	return out
}

func toMangaReader(r *manga.Reader, canDownload bool) MangaReader {
	out := MangaReader{
		VolumeRef: toVolumeRef(r.VolumeRef), MangaID: r.MangaID, Title: r.Title, PageVersion: r.ViewAt,
		Pages: make([]MangaPage, 0, len(r.Pages)), Page: r.Page, Finished: r.Finished,
		Prev: toVolumeRefPtr(r.Prev), Next: toVolumeRefPtr(r.Next), CanDownload: canDownload,
	}
	for _, p := range r.Pages {
		out.Pages = append(out.Pages, MangaPage{W: p.Width, H: p.Height})
	}
	return out
}

// downloadVolume sends a volume's file as it is, or a folder volume as a
// ZIP; via is the share link it came through, or nil.
func (s *server) downloadVolume(ctx context.Context, id int64, via *share.Link) (*huma.StreamResponse, error) {
	title, name, files, err := s.deps.Manga.VolumeFiles(ctx, id)
	if err != nil {
		return nil, toHTTP(err)
	}
	if len(files) == 1 && !strings.Contains(files[0].Name, "/") {
		f := files[0]
		return serveDownload(f.Path, f.Name, func() {
			s.recordDownload(ctx, activity.Download, title+" / "+f.Name, via)
		}), nil
	}
	return streamZip(name, savedEntries(files), func() { s.recordDownload(ctx, activity.Zip, title+" / "+name, via) })
}

// zipSeries sends every volume of a series as one ZIP; via is the share
// link it came through, or nil.
func (s *server) zipSeries(ctx context.Context, id int64, via *share.Link) (*huma.StreamResponse, error) {
	title, files, err := s.deps.Manga.SeriesFiles(ctx, id)
	if err != nil {
		return nil, toHTTP(err)
	}
	return streamZip(title, savedEntries(files), func() { s.recordDownload(ctx, activity.Zip, title, via) })
}

func savedEntries(files []manga.SavedFile) []zipEntry {
	entries := make([]zipEntry, 0, len(files))
	for _, f := range files {
		entries = append(entries, zipEntry{f.Path, f.Name})
	}
	return entries
}
