package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/aaronlin0122/hako/internal/share"
	"github.com/aaronlin0122/hako/web"
)

// previewDescription is how much of a description a link preview carries:
// apps that show one cut it near here anyway.
const previewDescription = 200

// Previews returns what a chat app shows for a link to a page of the web
// app: for a share link, what it opens, its description and its cover.
// A link behind a password, gone or to something marked R18 shows only the
// site's name, and no picture.
func Previews(deps Deps) func(*http.Request) *web.Preview {
	s := &server{deps: deps}
	return s.preview
}

func (s *server) preview(r *http.Request) *web.Preview {
	rest, ok := strings.CutPrefix(r.URL.Path, "/s/")
	if !ok {
		return nil
	}
	token, _, _ := strings.Cut(rest, "/")
	if token == "" {
		return nil
	}
	p := &web.Preview{URL: origin(r) + "/s/" + token}
	t, err := s.previewTarget(r.Context(), token)
	if err != nil || t.r18 {
		return p
	}
	p.Title, p.Description = t.title, clip(t.description, previewDescription)
	if t.image {
		p.Image = origin(r) + Prefix + "/s/" + token + "/cover"
	}
	return p
}

type previewTarget struct {
	title, description string
	image, r18         bool
}

// previewTarget is what a share link opens, as anyone without its password
// may see it; an error for a link behind a password or gone.
func (s *server) previewTarget(ctx context.Context, token string) (*previewTarget, error) {
	l, err := s.deps.Shares.Open(ctx, token, "")
	if err != nil {
		return nil, err
	}
	switch l.Target.Kind {
	case share.KindAnime:
		w, err := s.sharedWork(ctx, l)
		if err != nil {
			return nil, err
		}
		return &previewTarget{w.Title, w.Summary, w.HasPoster, w.R18}, nil
	case share.KindManga:
		d, err := s.sharedSeries(ctx, l)
		if err != nil {
			return nil, err
		}
		return &previewTarget{d.Title, d.Summary, d.HasCover, d.R18}, nil
	case share.KindResource:
		r, err := s.deps.Resources.Published(ctx, l.Target.ID)
		if err != nil {
			return nil, err
		}
		return &previewTarget{r.Title, r.Description, r.HasCover, r.R18}, nil
	}
	return nil, errors.ErrUnsupported
}

// origin is the address the request came to, so a preview's picture is
// fetched the way the link was. Over HTTPS that is the name the
// certificate was given for, not a Host header the client chose.
func origin(r *http.Request) string {
	if r.TLS != nil && r.TLS.ServerName != "" {
		return "https://" + r.TLS.ServerName
	}
	if r.TLS != nil {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}

// clip shortens text to about n characters on one line, ending in "…" when cut.
func clip(text string, n int) string {
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) <= n {
		return text
	}
	return string([]rune(text)[:n-1]) + "…"
}
