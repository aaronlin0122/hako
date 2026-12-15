// Package bangumi reads anime and book metadata from the Bangumi API (bgm.tv).
package bangumi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/hant"
)

// DefaultBaseURL is the public Bangumi API.
const DefaultBaseURL = "https://api.bgm.tv"

// ErrUnavailable means Bangumi could not be reached or answered with an error.
var ErrUnavailable = apperr.New(apperr.Upstream, "bangumi_unavailable")

// ErrNotFound means the subject does not exist.
var ErrNotFound = apperr.New(apperr.NotFound, "bangumi_not_found")

// Subject is an anime or a book as Bangumi describes it.
type Subject struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	NameCN        string `json:"name_cn"`
	Summary       string `json:"summary"`
	Date          string `json:"date"`
	Platform      string `json:"platform"`
	Eps           int    `json:"eps"`
	TotalEpisodes int    `json:"total_episodes"`
	// Volumes is how many volumes a book has, 0 if unknown.
	Volumes int `json:"volumes"`
	// Series is true for a book that is a whole series, not one volume.
	Series  bool `json:"series"`
	Infobox []struct {
		Key   string          `json:"key"`
		Value json.RawMessage `json:"value"`
	} `json:"infobox"`
	// NSFW is Bangumi's R18 mark.
	NSFW   bool `json:"nsfw"`
	Images struct {
		Large  string `json:"large"`
		Medium string `json:"medium"`
		Common string `json:"common"`
		Small  string `json:"small"`
	} `json:"images"`
}

// Title is the Chinese name, in Traditional characters, when there is one.
func (s *Subject) Title() string {
	if s.NameCN != "" {
		return hant.Convert(s.NameCN)
	}
	return s.Name
}

// Authors lists a book's authors as its infobox names them, those who
// drew it and wrote it, each once, in Traditional characters.
func (s *Subject) Authors() []string {
	var out []string
	for _, f := range s.Infobox {
		if f.Key != "作者" && f.Key != "作画" && f.Key != "原作" {
			continue
		}
		var one string
		var many []struct {
			V string `json:"v"`
		}
		var names []string
		if json.Unmarshal(f.Value, &one) == nil {
			names = strings.FieldsFunc(one, func(r rune) bool { return r == '、' || r == '/' || r == '，' || r == ',' })
		} else if json.Unmarshal(f.Value, &many) == nil {
			for _, m := range many {
				names = append(names, m.V)
			}
		}
		for _, n := range names {
			if n = hant.Convert(strings.TrimSpace(n)); n != "" && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	return out
}

// Episodes is the number of main episodes, preferring the broadcast count.
func (s *Subject) Episodes() int {
	if s.Eps > 0 {
		return s.Eps
	}
	return s.TotalEpisodes
}

// Episode is one main episode of a subject.
type Episode struct {
	ID              int64   `json:"id"`
	Ep              float64 `json:"ep"`
	Sort            float64 `json:"sort"`
	Name            string  `json:"name"`
	NameCN          string  `json:"name_cn"`
	AirDate         string  `json:"airdate"`
	DurationSeconds int     `json:"duration_seconds"`
	// Desc says what happens in it, often in Japanese.
	Desc string `json:"desc"`
}

// Title is the Chinese name, in Traditional characters, when there is one.
func (e *Episode) Title() string {
	if e.NameCN != "" {
		return hant.Convert(e.NameCN)
	}
	return e.Name
}

// Client calls the Bangumi API.
type Client struct {
	BaseURL   string
	UserAgent string
	HTTP      *http.Client
}

// New returns a client for the public API. Bangumi asks every client to send
// a User-Agent that names it.
func New(version string) *Client {
	return &Client{
		BaseURL:   DefaultBaseURL,
		UserAgent: "hako-media-server/" + version,
		HTTP:      &http.Client{Timeout: 20 * time.Second},
	}
}

// Kind is a kind of subject.
type Kind int

// The kinds of subject hako looks for, as Bangumi numbers them.
const (
	Book  Kind = 1
	Anime Kind = 2
)

// Search finds subjects of kind by keyword, best matches first.
func (c *Client) Search(ctx context.Context, kind Kind, keyword string, limit int) ([]Subject, error) {
	body, _ := json.Marshal(map[string]any{
		"keyword": keyword,
		"sort":    "match",
		"filter":  map[string]any{"type": []Kind{kind}},
	})
	var out struct {
		Data []Subject `json:"data"`
	}
	path := "/v0/search/subjects?limit=" + strconv.Itoa(limit)
	if err := c.do(ctx, http.MethodPost, path, body, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}

// Subject returns one subject.
func (c *Client) Subject(ctx context.Context, id int64) (*Subject, error) {
	var s Subject
	if err := c.do(ctx, http.MethodGet, "/v0/subjects/"+strconv.FormatInt(id, 10), nil, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// Episodes returns every main episode of a subject, in order.
func (c *Client) Episodes(ctx context.Context, subjectID int64) ([]Episode, error) {
	var all []Episode
	for offset := 0; ; {
		q := url.Values{
			"subject_id": {strconv.FormatInt(subjectID, 10)},
			"type":       {"0"},
			"limit":      {"100"},
			"offset":     {strconv.Itoa(offset)},
		}
		var page struct {
			Data  []Episode `json:"data"`
			Total int       `json:"total"`
		}
		if err := c.do(ctx, http.MethodGet, "/v0/episodes?"+q.Encode(), nil, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Data...)
		offset += len(page.Data)
		if len(page.Data) == 0 || offset >= page.Total {
			return all, nil
		}
	}
}

// Image downloads a cover image. Only Bangumi's image host is accepted.
func (c *Client) Image(ctx context.Context, imageURL string) ([]byte, error) {
	u, err := url.Parse(imageURL)
	if err != nil || u.Scheme != "https" || u.Host != "lain.bgm.tv" {
		return nil, fmt.Errorf("unexpected image URL %q", imageURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return nil, err
	}
	return c.send(req, 10<<20)
}

func (c *Client) do(ctx context.Context, method, path string, body []byte, out any) error {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, r)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	data, err := c.send(req, 8<<20)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return nil
}

func (c *Client) send(req *http.Request, maxBytes int64) ([]byte, error) {
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: %s %s: %s", ErrUnavailable, req.Method, req.URL.Path, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	// Over the limit is refused, not kept cut short.
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%w: %s %s: over %d bytes", ErrUnavailable, req.Method, req.URL.Path, maxBytes)
	}
	return data, nil
}
