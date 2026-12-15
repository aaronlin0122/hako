package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/anime"
	"github.com/aaronlin0122/hako/internal/place"
)

// BangumiSubject is a search hit.
type BangumiSubject struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	OriginalTitle string `json:"originalTitle"`
	AirDate       string `json:"airDate"`
	Platform      string `json:"platform"`
	Episodes      int    `json:"episodes"`
	ImageURL      string `json:"imageUrl"`
}

type searchInput struct {
	Q string `query:"q" minLength:"1" maxLength:"100"`
}

type searchOutput struct {
	Body []BangumiSubject
}

type previewInput struct {
	Body struct {
		Source    string `json:"source,omitempty" doc:"A folder or video on this computer"`
		Here      string `json:"here,omitempty" maxLength:"2000" doc:"Instead of source: a folder in the library, relative to its root, that becomes the work where it is"`
		SubjectID int64  `json:"subjectId"`
		Title     string `json:"title,omitempty" maxLength:"200" doc:"Replaces the Bangumi title"`
	}
}

// PreviewFile is one video found at the source.
type PreviewFile struct {
	Source    string   `json:"source"`
	Size      int64    `json:"size"`
	Number    float64  `json:"number" doc:"Recognised episode, 0 if none"`
	Skip      bool     `json:"skip"`
	Reason    string   `json:"reason" enum:"extra,unknown_number,duplicate,already_have," doc:"Why it is skipped"`
	Subtitles []string `json:"subtitles" doc:"Subtitle files that go with it, Traditional Chinese first"`
	Target    string   `json:"target" doc:"Path it would get in the library"`
}

type previewOutput struct {
	Body struct {
		Title         string        `json:"title"`
		OriginalTitle string        `json:"originalTitle"`
		AirDate       string        `json:"airDate"`
		Episodes      int           `json:"episodes"`
		WorkID        int64         `json:"workId" doc:"Set when the work is already in the library"`
		Folder        string        `json:"folder"`
		Files         []PreviewFile `json:"files"`
		TotalBytes    int64         `json:"totalBytes"`
		SameVolume    bool          `json:"sameVolume"`
		Linkable      bool          `json:"linkable"`
		InLibrary     bool          `json:"inLibrary" doc:"The source is already in the library: it can only be moved"`
		FreeBytes     uint64        `json:"freeBytes"`
		LastMode      string        `json:"lastMode" enum:"link,copy,move"`
		Metadata      string        `json:"metadata" enum:"tmdb,bangumi,bangumi_no_key" doc:"Where the title and summary come from: TMDB's Traditional Chinese, or Bangumi's text as it is because TMDB has none or no key is set"`
	}
}

// ImportItem is one file to add.
type ImportItem struct {
	Source    string   `json:"source"`
	Number    float64  `json:"number"`
	Subtitles []string `json:"subtitles,omitempty" maxItems:"20"`
}

type importInput struct {
	Body struct {
		SubjectID int64        `json:"subjectId"`
		Title     string       `json:"title" maxLength:"200"`
		Source    string       `json:"source,omitempty"`
		Mode      string       `json:"mode,omitempty" enum:"link,copy,move"`
		Here      string       `json:"here,omitempty" maxLength:"2000" doc:"Instead of source and mode: a folder in the library, relative to its root, that becomes the work where it is, its files staying as they are"`
		Items     []ImportItem `json:"items" maxItems:"2000"`
	}
}

type importOutput struct {
	Body struct {
		WorkID int64 `json:"workId"`
		JobID  int64 `json:"jobId"`
	}
}

func (s *server) registerAnimeAdmin() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "searchBangumi",
		Method:      http.MethodGet,
		Path:        "/admin/anime/search",
		Summary:     "Search Bangumi for a work",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *searchInput) (*searchOutput, error) {
		subjects, err := s.deps.Anime.Search(ctx, strings.TrimSpace(in.Q))
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &searchOutput{Body: make([]BangumiSubject, 0, len(subjects))}
		for i := range subjects {
			sub := &subjects[i]
			out.Body = append(out.Body, BangumiSubject{
				ID: sub.ID, Title: sub.Title(), OriginalTitle: sub.Name, AirDate: sub.Date,
				Platform: sub.Platform, Episodes: sub.Episodes(), ImageURL: sub.Images.Common,
			})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "previewImport",
		Method:      http.MethodPost,
		Path:        "/admin/anime/preview",
		Summary:     "What importing a folder would do",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *previewInput) (*previewOutput, error) {
		var p *anime.Preview
		var err error
		if in.Body.Here != "" {
			p, err = s.deps.Files.PreviewAnime(ctx, in.Body.Here, in.Body.SubjectID, in.Body.Title)
		} else {
			p, err = s.deps.Anime.Preview(ctx, in.Body.Source, in.Body.SubjectID, in.Body.Title)
		}
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &previewOutput{}
		b := &out.Body
		b.Title, b.OriginalTitle, b.AirDate, b.Episodes = p.Title, p.OriginalTitle, p.AirDate, p.Episodes
		b.WorkID, b.Folder, b.TotalBytes = p.WorkID, p.Folder, p.TotalBytes
		b.SameVolume, b.Linkable, b.InLibrary, b.FreeBytes, b.LastMode = p.SameVolume, p.Linkable, p.InLibrary, p.FreeBytes, string(p.LastMode)
		b.Metadata = p.Metadata
		b.Files = make([]PreviewFile, 0, len(p.Files))
		for _, f := range p.Files {
			if f.Subtitles == nil {
				f.Subtitles = []string{}
			}
			b.Files = append(b.Files, PreviewFile{
				Source: f.Source, Size: f.Size, Number: f.Number, Skip: f.Skip, Reason: f.Reason,
				Subtitles: f.Subtitles, Target: f.Target,
			})
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "startImport",
		Method:        http.MethodPost,
		Path:          "/admin/anime/import",
		Summary:       "Add the work now and queue its files",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, in *importInput) (*importOutput, error) {
		items := make([]anime.ImportItem, 0, len(in.Body.Items))
		for _, it := range in.Body.Items {
			items = append(items, anime.ImportItem{Source: it.Source, Number: it.Number, Subtitles: it.Subtitles})
		}
		req := anime.ImportRequest{
			SubjectID: in.Body.SubjectID, Title: in.Body.Title, Source: in.Body.Source,
			Mode: place.Mode(in.Body.Mode), Items: items,
		}
		var workID, jobID int64
		var err error
		if in.Body.Here != "" {
			workID, jobID, err = s.deps.Files.TagAnime(ctx, in.Body.Here, req)
		} else {
			workID, jobID, err = s.deps.Anime.StartImport(ctx, req)
		}
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &importOutput{}
		out.Body.WorkID, out.Body.JobID = workID, jobID
		return out, nil
	})
}
