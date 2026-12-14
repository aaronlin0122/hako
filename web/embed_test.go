package web

import (
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"
	"testing"
)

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
		Handler(func(*http.Request) *Preview { return nil }).ServeHTTP(rec, req)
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

func TestPreviewTagsAreEscapedAndTitleReplaced(t *testing.T) {
	index := []byte("<html><head><title>hako</title></head><body></body></html>")
	got := string(withPreview(index, &Preview{Title: `A "B" <C>`, Image: "https://h/x", URL: "https://h/s/t"}))
	for _, want := range []string{
		`<title>A &#34;B&#34; &lt;C&gt;</title>`,
		`<meta property="og:title" content="A &#34;B&#34; &lt;C&gt;" />`,
		`<meta property="og:image" content="https://h/x" />`,
		`<meta name="twitter:card" content="summary_large_image" />`,
		`<meta name="robots" content="noindex" />`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, "og:description") {
		t.Errorf("empty description written: %s", got)
	}

	page, err := os.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(page, manifestLink) || bytes.Contains(withPreview(page, &Preview{}), manifestLink) {
		t.Error("a share page still names the web app's manifest")
	}

	got = string(withPreview(index, &Preview{}))
	if !strings.Contains(got, `<title>hako</title>`) || strings.Contains(got, "og:image") ||
		!strings.Contains(got, `<meta name="twitter:card" content="summary" />`) {
		t.Errorf("bare preview: %s", got)
	}
}
