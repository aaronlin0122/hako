package tmdb

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/secret"
)

const goodKey = "0123456789abcdef0123456789abcdef"

func tw(name, overview string) map[string]any {
	return map[string]any{"translations": []map[string]any{
		{"iso_3166_1": "CN", "iso_639_1": "zh", "data": map[string]any{"name": "简体名", "overview": "简体"}},
		{"iso_3166_1": "TW", "iso_639_1": "zh", "data": map[string]any{"name": name, "title": "", "overview": overview}},
	}}
}

// fakeTMDB serves one show with two seasons, a show with no Taiwan text, and
// a film.
func fakeTMDB(t *testing.T) *httptest.Server {
	t.Helper()
	routes := map[string]any{
		"/configuration": map[string]any{},
		"/search/tv": map[string]any{"results": []map[string]any{
			{"id": 9, "first_air_date": "2030-01-01"}, // aired later: not it
			{"id": 1, "first_air_date": "2023-09-29"},
			{"id": 2, "first_air_date": "2024-01-05"},
		}},
		"/tv/1": map[string]any{
			"name": "葬送のフリーレン",
			"seasons": []map[string]any{
				{"season_number": 0, "air_date": "2026-01-01"},
				{"season_number": 1, "air_date": "2023-09-29"},
				{"season_number": 2, "air_date": "2026-01-16"},
			},
			"translations": tw("葬送的芙莉蓮", "勇者一行人打倒魔王之後。"),
		},
		"/tv/1/season/2": map[string]any{
			"episodes": []map[string]any{
				{"episode_number": 1, "name": "重新出發", "overview": "一行人離開北方。"},
				{"episode_number": 2, "name": "第 2 集"},
				{"episode_number": 3, "name": "フリーレンの旅", "overview": "旅は続く。"},
			},
			"translations": tw("第二季", "芙莉蓮再次踏上旅途。"),
		},
		"/tv/2": map[string]any{
			"seasons":      []map[string]any{{"season_number": 1, "air_date": "2024-01-05"}},
			"translations": map[string]any{"translations": []any{}},
		},
		"/tv/2/season/1": map[string]any{"episodes": []any{}, "translations": map[string]any{"translations": []any{}}},
		"/search/movie":  map[string]any{"results": []map[string]any{{"id": 7, "release_date": "2024-08-30"}}},
		"/movie/7": map[string]any{"translations": map[string]any{"translations": []map[string]any{
			{"iso_3166_1": "TW", "iso_639_1": "zh", "data": map[string]any{"title": "劇場版 測試", "overview": "電影簡介"}},
		}}},
		"/tv/1/images": map[string]any{
			"posters": []map[string]any{
				{"file_path": "/show-ja.jpg", "iso_639_1": "ja", "vote_average": 5.5, "vote_count": 4},
				{"file_path": "/show-en.jpg", "iso_639_1": "en", "vote_average": 9, "vote_count": 9},
				{"file_path": "/weird.png", "iso_639_1": "ja", "vote_average": 10, "vote_count": 9},
			},
			"backdrops": []map[string]any{
				{"file_path": "/logo.jpg", "iso_639_1": "ja", "vote_average": 6, "vote_count": 3},
				{"file_path": "/plain-low.jpg", "iso_639_1": nil, "vote_average": 5.2, "vote_count": 2},
				{"file_path": "/plain-high.jpg", "iso_639_1": nil, "vote_average": 5.2, "vote_count": 8},
			},
		},
		"/tv/1/season/1/images": map[string]any{"posters": []any{}},
		"/tv/1/season/2/images": map[string]any{"posters": []map[string]any{
			{"file_path": "/s2-zh.jpg", "iso_639_1": "zh", "vote_average": 8, "vote_count": 1},
			{"file_path": "/s2-ja-low.jpg", "iso_639_1": "ja", "vote_average": 5.1, "vote_count": 1},
			{"file_path": "/s2-ja.jpg", "iso_639_1": "ja", "vote_average": 5.3, "vote_count": 2},
		}},
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/w780/s2-ja.jpg" {
			_, _ = w.Write([]byte("jpeg"))
			return
		}
		if r.URL.Query().Get("api_key") != goodKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(body)
	}))
}

func newClient(t *testing.T) *Client {
	t.Helper()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	box, err := secret.OpenBox(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := fakeTMDB(t)
	t.Cleanup(srv.Close)
	c := New(conn, box)
	c.BaseURL, c.ImageBaseURL = srv.URL, srv.URL+"/"
	return c
}

func TestLookup(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()
	if info, err := c.Lookup(ctx, Work{Name: "葬送のフリーレン", AirDate: "2026-01-16"}); info != nil || err != nil {
		t.Fatalf("without a key: %+v %v", info, err)
	}
	if err := c.SetKey(ctx, "wrong"); !errors.Is(err, ErrKeyRejected) {
		t.Fatalf("wrong key: %v", err)
	}
	if err := c.SetKey(ctx, " "+goodKey+" "); err != nil || !c.Configured(ctx) {
		t.Fatalf("good key: %v", err)
	}

	// The second season, found by its air date.
	info, err := c.Lookup(ctx, Work{Name: "葬送のフリーレン 第2期", NameCN: "葬送的芙莉莲 第二季", AirDate: "2026-01-16"})
	if err != nil || info == nil {
		t.Fatalf("lookup: %+v %v", info, err)
	}
	if info.Match != (Match{Kind: TV, ID: 1, Season: 2}) || info.Title != "葬送的芙莉蓮 第二季" ||
		info.Overview != "芙莉蓮再次踏上旅途。" {
		t.Errorf("info: %+v", info)
	}
	if len(info.Episodes) != 1 || info.Episodes[1] != (Episode{Title: "重新出發", Overview: "一行人離開北方。"}) {
		t.Errorf("episodes: %v", info.Episodes)
	}

	// No Taiwan translation: found, but nothing to show.
	info, err = c.Lookup(ctx, Work{Name: "Another", AirDate: "2024-01-07"})
	if err != nil || info == nil || info.Title != "" || info.Overview != "" {
		t.Errorf("untranslated: %+v %v", info, err)
	}

	// Nothing aired near that date.
	if info, err := c.Lookup(ctx, Work{Name: "Nothing", AirDate: "2010-04-01"}); info != nil || err != nil {
		t.Errorf("no match: %+v %v", info, err)
	}

	info, err = c.Lookup(ctx, Work{Name: "Film", AirDate: "2024-09-01", Movie: true})
	if err != nil || info == nil || info.Title != "劇場版 測試" || info.Overview != "電影簡介" {
		t.Errorf("movie: %+v %v", info, err)
	}

	if err := c.SetKey(ctx, ""); err != nil || c.Configured(ctx) {
		t.Fatalf("cleared: %v", err)
	}
}

// A failed request is logged; its error must not carry a v3 key.
func TestUnreachableHidesKey(t *testing.T) {
	c := newClient(t)
	ctx := t.Context()
	if err := c.SetKey(ctx, goodKey); err != nil {
		t.Fatal(err)
	}
	c.BaseURL = "http://127.0.0.1:1"
	_, err := c.Fetch(ctx, Match{Kind: TV, ID: 1, Season: 1})
	if !errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), goodKey) {
		t.Fatalf("err = %v", err)
	}
}
