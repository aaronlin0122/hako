package bangumi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func testClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := New("test")
	c.BaseURL = srv.URL
	return c
}

func TestSearchSendsKeywordAndUserAgent(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v0/search/subjects" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		if ua := r.Header.Get("User-Agent"); ua != "hako-media-server/test" {
			t.Errorf("User-Agent = %q", ua)
		}
		var body struct {
			Keyword string `json:"keyword"`
			Filter  struct {
				Type []int `json:"type"`
			} `json:"filter"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Keyword != "芙莉蓮" || len(body.Filter.Type) != 1 || body.Filter.Type[0] != 2 {
			t.Errorf("body = %+v", body)
		}
		fmt.Fprint(w, `{"data":[{"id":400602,"name":"葬送のフリーレン","name_cn":"葬送的芙莉莲","date":"2023-09-29","eps":28}]}`)
	})
	got, err := c.Search(context.Background(), "芙莉蓮", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != 400602 || got[0].Title() != "葬送的芙莉莲" || got[0].Episodes() != 28 {
		t.Fatalf("got %+v", got)
	}
}

func TestEpisodesPages(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		if r.URL.Query().Get("type") != "0" {
			t.Errorf("type = %q", r.URL.Query().Get("type"))
		}
		var data []map[string]any
		for i := offset; i < min(offset+100, 150); i++ {
			data = append(data, map[string]any{"id": i, "ep": i + 1, "sort": i + 1})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "total": 150})
	})
	eps, err := c.Episodes(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(eps) != 150 || eps[149].Ep != 150 {
		t.Fatalf("got %d episodes", len(eps))
	}
}

func TestErrors(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v0/subjects/1" {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "boom", http.StatusBadGateway)
	})
	if _, err := c.Subject(context.Background(), 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing subject: %v", err)
	}
	if _, err := c.Subject(context.Background(), 2); !errors.Is(err, ErrUnavailable) {
		t.Errorf("server error: %v", err)
	}
	if _, err := c.Image(context.Background(), "https://evil.example/a.jpg"); err == nil {
		t.Error("image from another host was accepted")
	}
}
