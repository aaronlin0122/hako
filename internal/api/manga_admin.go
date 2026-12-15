package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/manga"
	"github.com/aaronlin0122/hako/internal/place"
)

// BangumiBook is a book found on Bangumi.
type BangumiBook struct {
	ID            int64    `json:"id"`
	Title         string   `json:"title"`
	OriginalTitle string   `json:"originalTitle"`
	Date          string   `json:"date"`
	Platform      string   `json:"platform" doc:"Bangumi's kind of book, such as 漫画 or 小说"`
	Volumes       int      `json:"volumes" doc:"0 if unknown"`
	Series        bool     `json:"series" doc:"A whole series rather than one volume"`
	Authors       []string `json:"authors"`
	ImageURL      string   `json:"imageUrl"`
}

type searchBooksOutput struct {
	Body []BangumiBook
}

type mangaPreviewInput struct {
	Body struct {
		Source    string `json:"source,omitempty" doc:"A folder or volume on this computer"`
		Here      string `json:"here,omitempty" maxLength:"2000" doc:"Instead of source: a folder in the library, relative to its root, that becomes the series where it is"`
		SubjectID int64  `json:"subjectId" doc:"The Bangumi book; 0 for a series named by title alone"`
		Title     string `json:"title,omitempty" maxLength:"200" doc:"Replaces Bangumi's title; required without a book"`
	}
}

// PreviewVolume is one volume found at the source.
type PreviewVolume struct {
	Source string  `json:"source"`
	Name   string  `json:"name"`
	Format string  `json:"format" enum:"zip,rar,7z,folder,pdf,epub"`
	Size   int64   `json:"size"`
	Number float64 `json:"number" doc:"Recognised volume, 0 if none"`
	Skip   bool    `json:"skip"`
	Reason string  `json:"reason" enum:"duplicate,already_have,rar_parts," doc:"Why it is skipped"`
	Target string  `json:"target" doc:"Path it would get in the library"`
}

type mangaPreviewOutput struct {
	Body struct {
		Title         string          `json:"title"`
		OriginalTitle string          `json:"originalTitle"`
		Authors       []string        `json:"authors"`
		Date          string          `json:"date"`
		TotalVolumes  int             `json:"totalVolumes"`
		MangaID       int64           `json:"mangaId" doc:"Set when the series is already in the library"`
		R18           bool            `json:"r18" doc:"The series' R18 mark: its own once in the library, else Bangumi's"`
		Folder        string          `json:"folder"`
		Volumes       []PreviewVolume `json:"volumes"`
		TotalBytes    int64           `json:"totalBytes"`
		SameVolume    bool            `json:"sameVolume"`
		Linkable      bool            `json:"linkable"`
		InLibrary     bool            `json:"inLibrary" doc:"The source is already in the library: it can only be moved"`
		FreeBytes     uint64          `json:"freeBytes"`
		LastMode      string          `json:"lastMode" enum:"link,copy,move"`
	}
}

// MangaImportItem is one volume to add.
type MangaImportItem struct {
	Source string  `json:"source"`
	Number float64 `json:"number" minimum:"0" maximum:"999" doc:"0 for none: sorted by name"`
}

type mangaImportInput struct {
	Body struct {
		SubjectID int64             `json:"subjectId"`
		Title     string            `json:"title" maxLength:"200"`
		Source    string            `json:"source,omitempty"`
		Mode      string            `json:"mode,omitempty" enum:"link,copy,move"`
		Here      string            `json:"here,omitempty" maxLength:"2000" doc:"Instead of source and mode: a folder in the library, relative to its root, that becomes the series where it is, its volumes staying as they are"`
		Items     []MangaImportItem `json:"items" maxItems:"2000"`
		R18       bool              `json:"r18,omitempty" doc:"Marks a new series R18; one in the library keeps its own mark"`
	}
}

type mangaImportOutput struct {
	Body struct {
		MangaID int64 `json:"mangaId"`
		JobID   int64 `json:"jobId"`
	}
}

// AdminManga is a series in the admin's list.
type AdminManga struct {
	ID           int64     `json:"id"`
	BangumiID    int64     `json:"bangumiId" doc:"0 for a series entered by hand"`
	Title        string    `json:"title"`
	HasCover     bool      `json:"hasCover"`
	ImageVersion int64     `json:"imageVersion"`
	R18          bool      `json:"r18"`
	Volumes      int       `json:"volumes"`
	Pending      int       `json:"pending" doc:"Volumes whose pages are not made yet"`
	Failed       int       `json:"failed" doc:"Volumes whose pages could not be made"`
	SizeBytes    int64     `json:"sizeBytes"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type adminMangaOutput struct {
	Body []AdminManga
}

type mangaEditInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Title   string `json:"title" minLength:"1" maxLength:"200"`
		Summary string `json:"summary" maxLength:"5000"`
		Authors string `json:"authors" maxLength:"200"`
		R18     bool   `json:"r18"`
	}
}

type volumeNumberInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Number float64 `json:"number" minimum:"0" maximum:"999" doc:"0 for none: sorted by name"`
	}
}

type removeMangaInput struct {
	ID          int64 `path:"id"`
	DeleteFiles bool  `query:"deleteFiles" doc:"Also move its files to the library's trash"`
}

type matchingMangaInput struct {
	Q string `query:"q" minLength:"1" maxLength:"200" required:"true" doc:"Part of a title, original title, author or folder name"`
}

func (s *server) registerMangaAdmin() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "searchBooks",
		Method:      http.MethodGet,
		Path:        "/admin/manga/search",
		Summary:     "Search Bangumi for a book",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *searchInput) (*searchBooksOutput, error) {
		subjects, err := s.deps.Manga.Search(ctx, strings.TrimSpace(in.Q))
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &searchBooksOutput{Body: make([]BangumiBook, 0, len(subjects))}
		for i := range subjects {
			sub := &subjects[i]
			authors := sub.Authors()
			if authors == nil {
				authors = []string{}
			}
			out.Body = append(out.Body, BangumiBook{
				ID: sub.ID, Title: sub.Title(), OriginalTitle: sub.Name, Date: sub.Date, Platform: sub.Platform,
				Volumes: sub.Volumes, Series: sub.Series, Authors: authors, ImageURL: sub.Images.Common,
			})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "previewMangaImport",
		Method:      http.MethodPost,
		Path:        "/admin/manga/preview",
		Summary:     "What importing a folder of volumes would do",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *mangaPreviewInput) (*mangaPreviewOutput, error) {
		var p *manga.Preview
		var err error
		if in.Body.Here != "" {
			p, err = s.deps.Files.PreviewManga(ctx, in.Body.Here, in.Body.SubjectID, in.Body.Title)
		} else {
			p, err = s.deps.Manga.Preview(ctx, in.Body.Source, in.Body.SubjectID, in.Body.Title)
		}
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &mangaPreviewOutput{}
		b := &out.Body
		b.Title, b.OriginalTitle, b.Authors, b.Date = p.Title, p.OriginalTitle, p.Authors, p.Date
		if b.Authors == nil {
			b.Authors = []string{}
		}
		b.TotalVolumes, b.MangaID, b.Folder, b.TotalBytes = p.TotalVolumes, p.MangaID, p.Folder, p.TotalBytes
		b.R18 = p.R18
		b.SameVolume, b.Linkable, b.InLibrary, b.FreeBytes, b.LastMode = p.SameVolume, p.Linkable, p.InLibrary, p.FreeBytes, string(p.LastMode)
		b.Volumes = make([]PreviewVolume, 0, len(p.Volumes))
		for _, v := range p.Volumes {
			b.Volumes = append(b.Volumes, PreviewVolume{
				Source: v.Source, Name: v.Name, Format: string(v.Format), Size: v.Size, Number: v.Number,
				Skip: v.Skip, Reason: v.Reason, Target: v.Target,
			})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "startMangaImport",
		Method:        http.MethodPost,
		Path:          "/admin/manga/import",
		Summary:       "Add the series now and queue its volumes",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, in *mangaImportInput) (*mangaImportOutput, error) {
		items := make([]manga.ImportItem, 0, len(in.Body.Items))
		for _, it := range in.Body.Items {
			items = append(items, manga.ImportItem{Source: it.Source, Number: it.Number})
		}
		req := manga.ImportRequest{
			SubjectID: in.Body.SubjectID, Title: in.Body.Title, Source: in.Body.Source,
			Mode: place.Mode(in.Body.Mode), Items: items, R18: in.Body.R18,
		}
		var id, jobID int64
		var err error
		if in.Body.Here != "" {
			id, jobID, err = s.deps.Files.TagManga(ctx, in.Body.Here, req)
		} else {
			id, jobID, err = s.deps.Manga.StartImport(ctx, req)
		}
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &mangaImportOutput{}
		out.Body.MangaID, out.Body.JobID = id, jobID
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "matchingManga",
		Method:      http.MethodGet,
		Path:        "/admin/manga/matching",
		Summary:     "Which series a filter finds, Traditional and Simplified Chinese alike",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *matchingMangaInput) (*matchingWorksOutput, error) {
		ids, err := s.deps.Manga.Matching(ctx, in.Q)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &matchingWorksOutput{}
		out.Body.IDs = ids
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "adminManga",
		Method:      http.MethodGet,
		Path:        "/admin/manga",
		Summary:     "Every series, for managing them",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*adminMangaOutput, error) {
		list, err := s.deps.Manga.List(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &adminMangaOutput{Body: make([]AdminManga, 0, len(list))}
		for _, m := range list {
			out.Body = append(out.Body, AdminManga{
				ID: m.ID, BangumiID: m.BangumiID, Title: m.Title, HasCover: m.HasCover, ImageVersion: m.CoverAt,
				R18: m.R18, Volumes: m.Volumes, Pending: m.Pending, Failed: m.Failed, SizeBytes: m.SizeBytes,
				UpdatedAt: m.UpdatedAt,
			})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "editManga",
		Method:        http.MethodPut,
		Path:          "/admin/manga/{id}",
		Summary:       "Change a series' title, summary, authors and R18 mark",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *mangaEditInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Manga.Update(ctx, in.ID, manga.Edit{
			Title: in.Body.Title, Summary: in.Body.Summary, Authors: in.Body.Authors, R18: in.Body.R18,
		}))
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "refreshManga",
		Method:        http.MethodPost,
		Path:          "/admin/manga/{id}/refresh",
		Summary:       "Read a series' summary, authors and cover from Bangumi again",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *idInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Manga.Refresh(ctx, in.ID))
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "removeManga",
		Method:        http.MethodDelete,
		Path:          "/admin/manga/{id}",
		Summary:       "Take a series out of the library",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *removeMangaInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Manga.RemoveSeries(ctx, in.ID, in.DeleteFiles))
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "setVolumeNumber",
		Method:        http.MethodPut,
		Path:          "/admin/manga/volumes/{id}/number",
		Summary:       "Change which volume a volume is",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *volumeNumberInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Manga.SetNumber(ctx, in.ID, in.Body.Number))
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "rebuildVolume",
		Method:        http.MethodPost,
		Path:          "/admin/manga/volumes/{id}/rebuild",
		Summary:       "Make a volume's pages again",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, in *idInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Manga.Rebuild(ctx, in.ID))
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "removeVolume",
		Method:        http.MethodDelete,
		Path:          "/admin/manga/volumes/{id}",
		Summary:       "Take a volume out of the library",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *removeMangaInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Manga.RemoveVolume(ctx, in.ID, in.DeleteFiles))
	})
}
