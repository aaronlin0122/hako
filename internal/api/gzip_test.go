package api

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
)

func TestServeGzipped(t *testing.T) {
	body := strings.Repeat("Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,台詞\n", 200)
	path := filepath.Join(t.TempDir(), "sub.ass")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	get := func(header http.Header) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/sub.ass", nil)
		r.Header = header
		w := httptest.NewRecorder()
		serveGzipped(path, "text/x-ssa; charset=utf-8", "private, no-cache").Body(humago.NewContext(&huma.Operation{}, r, w))
		return w
	}

	w := get(http.Header{"Accept-Encoding": {"gzip, br"}})
	if w.Header().Get("Content-Encoding") != "gzip" || w.Body.Len() >= len(body) {
		t.Fatalf("gzip: encoding %q, %d bytes of %d", w.Header().Get("Content-Encoding"), w.Body.Len(), len(body))
	}
	zr, err := gzip.NewReader(bytes.NewReader(w.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := io.ReadAll(zr); string(got) != body {
		t.Fatal("gzipped body differs from the file")
	}
	if w.Header().Get("Vary") != "Accept-Encoding" || w.Header().Get("Content-Type") != "text/x-ssa; charset=utf-8" {
		t.Fatalf("headers: %v", w.Header())
	}

	// A revalidation of an unchanged file gets 304.
	w = get(http.Header{"Accept-Encoding": {"gzip"}, "If-Modified-Since": {time.Now().Add(time.Hour).UTC().Format(http.TimeFormat)}})
	if w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Fatalf("revalidation: %d, %d bytes", w.Code, w.Body.Len())
	}

	// Without gzip, or for a range, the plain file.
	for _, h := range []http.Header{{}, {"Accept-Encoding": {"gzip"}, "Range": {"bytes=0-9"}}} {
		w = get(h)
		if w.Header().Get("Content-Encoding") != "" || !strings.HasPrefix(body, w.Body.String()) || w.Body.Len() == 0 {
			t.Fatalf("plain %v: encoding %q, body %q", h, w.Header().Get("Content-Encoding"), w.Body.String()[:min(20, w.Body.Len())])
		}
	}
}
