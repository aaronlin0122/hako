package web

import (
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path"
	"testing"
)

func TestAcceptsGzip(t *testing.T) {
	for header, want := range map[string]bool{
		"":                        false,
		"gzip":                    true,
		"gzip, deflate, br, zstd": true,
		"br;q=1.0, GZIP;q=0.5":    true,
		"gzip;q=0":                false,
		"*":                       true,
		"identity":                false,
		"*;q=0, gzip":             true,
		"gzip;foo=1;q=0":          false,
		"gzip; q=0.000":           false,
		"*;q=0.5":                 true,
	} {
		if got := acceptsGzip(header); got != want {
			t.Errorf("acceptsGzip(%q) = %v, want %v", header, got, want)
		}
	}
}

func TestAssetsAreGzippedForBrowsersThatTakeIt(t *testing.T) {
	root, _ := fs.Sub(dist, "dist")
	scripts, _ := fs.Glob(root, "assets/*.js")
	if len(scripts) == 0 {
		t.Skip("web/dist is not built")
	}
	name := scripts[0]
	raw, err := fs.ReadFile(root, name)
	if err != nil {
		t.Fatal(err)
	}
	get := func(encoding string) *http.Response {
		req := httptest.NewRequest(http.MethodGet, "/"+name, nil)
		if encoding != "" {
			req.Header.Set("Accept-Encoding", encoding)
		}
		rec := httptest.NewRecorder()
		Handler().ServeHTTP(rec, req)
		return rec.Result()
	}

	res := get("gzip, br")
	if res.Header.Get("Content-Encoding") != "gzip" || res.Header.Get("Content-Type") != compressible[path.Ext(name)] ||
		res.Header.Get("Vary") != "Accept-Encoding" {
		t.Fatalf("headers: %v", res.Header)
	}
	zr, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(zr)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("gzipped body differs: %v", err)
	}

	res = get("")
	body, _ := io.ReadAll(res.Body)
	if res.Header.Get("Content-Encoding") != "" || !bytes.Equal(body, raw) {
		t.Fatalf("plain: %v, %d bytes", res.Header, len(body))
	}
}
