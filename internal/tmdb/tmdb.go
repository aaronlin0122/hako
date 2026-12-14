// Package tmdb reads Traditional Chinese (Taiwan) titles, synopses and
// episode titles of anime from The Movie Database, whose zh-TW text is
// written by people rather than converted. It needs an API key the admin
// enters; without one it finds nothing.
package tmdb

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/secret"
)

// DefaultBaseURL is TMDB's API.
const DefaultBaseURL = "https://api.themoviedb.org/3"

const (
	keySetting = "tmdb_key"
	language   = "zh-TW"
)

// Errors of the API key and of reaching TMDB.
var (
	ErrKeyRejected = apperr.New(apperr.Invalid, "tmdb_key_rejected")
	ErrUnavailable = apperr.New(apperr.Upstream, "tmdb_unavailable")
)

// Kinds of TMDB entries.
const (
	TV    = "tv"
	Movie = "movie"
)

// Match is the TMDB entry of a work: a show and one of its seasons, or a
// film. TMDB keeps sequels as seasons of one show where Bangumi has a
// subject for each.
type Match struct {
	Kind   string
	ID     int64
	Season int
}

// Info is the Traditional Chinese text of a match. Any of it may be empty
// where nobody has written it yet.
type Info struct {
	Match    Match
	Title    string
	Overview string
	// Episodes maps an episode number of the season to its text.
	Episodes map[int]Episode
}

// Episode is the Traditional Chinese text of one episode; either may be empty.
type Episode struct {
	Title    string
	Overview string
}

// Work is what is known of a work from Bangumi, to find it on TMDB.
type Work struct {
	// Name is the original (Japanese) title, NameCN the Chinese one.
	Name, NameCN string
	// AirDate is YYYY-MM-DD of the first broadcast or release.
	AirDate string
	Movie   bool
}

// Client calls the TMDB API with the key kept in the settings.
type Client struct {
	BaseURL      string
	ImageBaseURL string
	HTTP         *http.Client
	db           *sql.DB
	box          *secret.Box
}

// New returns a client that reads its key from db, sealed with box.
func New(db *sql.DB, box *secret.Box) *Client {
	return &Client{BaseURL: DefaultBaseURL, ImageBaseURL: ImageBaseURL, HTTP: &http.Client{Timeout: 20 * time.Second},
		db: db, box: box}
}

func (c *Client) key(ctx context.Context) string {
	var stored string
	if err := c.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, keySetting).Scan(&stored); err != nil {
		return ""
	}
	sealed, err := base64.StdEncoding.DecodeString(stored)
	if err != nil {
		return ""
	}
	plain, err := c.box.Open(sealed)
	if err != nil {
		return ""
	}
	return string(plain)
}

// Configured reports whether a key is set.
func (c *Client) Configured(ctx context.Context) bool { return c.key(ctx) != "" }

// SetKey checks key with TMDB and keeps it; an empty key removes it. Both
// the v3 API key and the v4 read access token are accepted.
func (c *Client) SetKey(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		_, err := c.db.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, keySetting)
		return err
	}
	var ignored struct{}
	if err := c.get(ctx, key, "/configuration", nil, &ignored); err != nil {
		return err
	}
	_, err := c.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
		keySetting, base64.StdEncoding.EncodeToString(c.box.Seal([]byte(key))))
	return err
}

// Lookup finds w on TMDB and returns its text, or nil when there is no key
// or no entry that matches.
func (c *Client) Lookup(ctx context.Context, w Work) (*Info, error) {
	key := c.key(ctx)
	if key == "" {
		return nil, nil
	}
	m, err := c.find(ctx, key, w)
	if err != nil || m == nil {
		return nil, err
	}
	return c.fetch(ctx, key, *m)
}

// Fetch returns the text of a match found earlier, or nil without a key.
func (c *Client) Fetch(ctx context.Context, m Match) (*Info, error) {
	key := c.key(ctx)
	if key == "" {
		return nil, nil
	}
	return c.fetch(ctx, key, m)
}

// How far apart Bangumi's and TMDB's first air dates may be: they differ
// by time zone, and by a preview broadcast or a festival screening.
const sameDays = 45

func (c *Client) find(ctx context.Context, key string, w Work) (*Match, error) {
	aired, ok := parseDate(w.AirDate)
	if !ok {
		return nil, nil
	}
	for _, query := range []string{w.Name, w.NameCN} {
		if query == "" {
			continue
		}
		var m *Match
		var err error
		if w.Movie {
			m, err = c.findMovie(ctx, key, query, aired)
		} else {
			m, err = c.findShow(ctx, key, query, aired)
		}
		if err != nil || m != nil {
			return m, err
		}
	}
	return nil, nil
}

func (c *Client) findMovie(ctx context.Context, key, query string, aired time.Time) (*Match, error) {
	var res struct {
		Results []struct {
			ID          int64  `json:"id"`
			ReleaseDate string `json:"release_date"`
		} `json:"results"`
	}
	if err := c.get(ctx, key, "/search/movie", url.Values{"query": {query}}, &res); err != nil {
		return nil, err
	}
	for _, r := range res.Results {
		if d, ok := parseDate(r.ReleaseDate); ok && daysApart(d, aired) <= sameDays {
			return &Match{Kind: Movie, ID: r.ID}, nil
		}
	}
	return nil, nil
}

// findShow looks through the first few shows found for the season that
// began when the work did.
func (c *Client) findShow(ctx context.Context, key, query string, aired time.Time) (*Match, error) {
	var res struct {
		Results []struct {
			ID           int64  `json:"id"`
			FirstAirDate string `json:"first_air_date"`
		} `json:"results"`
	}
	if err := c.get(ctx, key, "/search/tv", url.Values{"query": {query}}, &res); err != nil {
		return nil, err
	}
	for i, r := range res.Results {
		if i == 5 {
			break
		}
		// A show cannot have a season that airs before the show does.
		if first, ok := parseDate(r.FirstAirDate); !ok || first.After(aired.AddDate(0, 0, sameDays)) {
			continue
		}
		var show showDetails
		if err := c.get(ctx, key, "/tv/"+strconv.FormatInt(r.ID, 10), url.Values{"language": {language}}, &show); err != nil {
			return nil, err
		}
		best, bestDays := -1, sameDays+1
		for _, s := range show.Seasons {
			d, ok := parseDate(s.AirDate)
			if s.SeasonNumber < 1 || !ok {
				continue
			}
			if n := daysApart(d, aired); n < bestDays {
				best, bestDays = s.SeasonNumber, n
			}
		}
		if best > 0 {
			return &Match{Kind: TV, ID: r.ID, Season: best}, nil
		}
	}
	return nil, nil
}

type showDetails struct {
	Name     string `json:"name"`
	Overview string `json:"overview"`
	Seasons  []struct {
		SeasonNumber int    `json:"season_number"`
		AirDate      string `json:"air_date"`
	} `json:"seasons"`
	Translations translations `json:"translations"`
}

type translations struct {
	Translations []struct {
		Country  string `json:"iso_3166_1"`
		Language string `json:"iso_639_1"`
		Data     struct {
			Name     string `json:"name"`
			Title    string `json:"title"`
			Overview string `json:"overview"`
		} `json:"data"`
	} `json:"translations"`
}

// taiwan returns the zh-TW translation's name and overview. Asking for
// zh-TW alone is not enough: TMDB answers with the original title where
// there is no translation.
func (t translations) taiwan() (name, overview string) {
	for _, tr := range t.Translations {
		if tr.Language == "zh" && tr.Country == "TW" {
			return Chinese(tr.Data.Name + tr.Data.Title), strings.TrimSpace(tr.Data.Overview)
		}
	}
	return "", ""
}

func (c *Client) fetch(ctx context.Context, key string, m Match) (*Info, error) {
	info := &Info{Match: m, Episodes: map[int]Episode{}}
	q := url.Values{"language": {language}, "append_to_response": {"translations"}}
	if m.Kind == Movie {
		var movie struct {
			Translations translations `json:"translations"`
		}
		if err := c.get(ctx, key, "/movie/"+strconv.FormatInt(m.ID, 10), q, &movie); err != nil {
			return nil, err
		}
		info.Title, info.Overview = movie.Translations.taiwan()
		return info, nil
	}

	var show showDetails
	if err := c.get(ctx, key, "/tv/"+strconv.FormatInt(m.ID, 10), q, &show); err != nil {
		return nil, err
	}
	info.Title, info.Overview = show.Translations.taiwan()
	var season struct {
		Name     string `json:"name"`
		Overview string `json:"overview"`
		Episodes []struct {
			Number   int    `json:"episode_number"`
			Name     string `json:"name"`
			Overview string `json:"overview"`
		} `json:"episodes"`
		Translations translations `json:"translations"`
	}
	path := "/tv/" + strconv.FormatInt(m.ID, 10) + "/season/" + strconv.Itoa(m.Season)
	if err := c.get(ctx, key, path, q, &season); err != nil {
		return nil, err
	}
	name, overview := season.Translations.taiwan()
	// A later season is its own work: name it as TMDB names the season,
	// unless that is only its number.
	if m.Season > 1 && info.Title != "" && name != "" && !numbered.MatchString(name) {
		info.Title += " " + name
	}
	if overview != "" {
		info.Overview = overview
	}
	for _, e := range season.Episodes {
		ep := Episode{Title: Chinese(e.Name), Overview: Chinese(e.Overview)}
		if numbered.MatchString(ep.Title) {
			ep.Title = ""
		}
		if ep != (Episode{}) {
			info.Episodes[e.Number] = ep
		}
	}
	return info, nil
}

// numbered matches a placeholder name that only counts: "第 3 集", "第 2 季",
// "Episode 3", "Season 2".
var numbered = regexp.MustCompile(`^(第\s*\d+\s*[集話话季]|(Episode|Season)\s*\d+)$`)

// Chinese returns s trimmed, or "" when it is not Chinese: it has kana, or
// no Han at all. TMDB falls back to the Japanese or English original where a
// translation is missing, and Bangumi often has only the Japanese.
func Chinese(s string) string {
	s = strings.TrimSpace(s)
	han := false
	for _, r := range s {
		if unicode.In(r, unicode.Hiragana, unicode.Katakana) {
			return ""
		}
		han = han || unicode.Is(unicode.Han, r)
	}
	if !han {
		return ""
	}
	return s
}

func parseDate(s string) (time.Time, bool) {
	t, err := time.Parse(time.DateOnly, s)
	return t, err == nil
}

func daysApart(a, b time.Time) int {
	return int(math.Abs(a.Sub(b).Hours()) / 24)
}

func (c *Client) get(ctx context.Context, key, path string, q url.Values, out any) error {
	if q == nil {
		q = url.Values{}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return err
	}
	// A v4 read access token is a JWT; a v3 key goes in the query.
	if strings.HasPrefix(key, "eyJ") {
		req.Header.Set("Authorization", "Bearer "+key)
	} else {
		q.Set("api_key", key)
	}
	req.URL.RawQuery = q.Encode()
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		// The error names the URL, a v3 key in its query included; it is
		// logged, so it names the path alone.
		if uerr := (*url.Error)(nil); errors.As(err, &uerr) {
			err = fmt.Errorf("%s %s: %w", uerr.Op, path, uerr.Err)
		}
		return errors.Join(ErrUnavailable, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return ErrKeyRejected
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("%w: GET %s: %s", ErrUnavailable, path, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return errors.Join(ErrUnavailable, err)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return errors.Join(ErrUnavailable, err)
	}
	return nil
}
