// Package web serves the built React app from web/dist, which is embedded
// into the hako executable. Run `vp build` in web/ before `go build`.
package web

import (
	"bytes"
	"compress/gzip"
	"embed"
	"html"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/aaronlin0122/hako/internal/httpgzip"
)

//go:embed all:dist
var dist embed.FS

// Preview is what a chat app shows for a link to a page: a title, a line
// or two and a picture, as absolute addresses. An empty Title shows the
// site's name alone.
type Preview struct {
	Title, Description, Image, URL string
}

// Handler serves static files and falls back to index.html for client-side
// routes. Hashed files under /assets are cached for a year, and gzipped for
// browsers that take it: friends load them over Tailscale. index.html is
// revalidated on every load so new versions show up at once. preview gives
// the page a link preview, and keeps it out of search engines; nil for a
// page without one.
func Handler(preview func(*http.Request) *Preview) http.Handler {
	root, _ := fs.Sub(dist, "dist")
	files := http.FileServerFS(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" && name != "index.html" {
			if fi, err := fs.Stat(root, name); err == nil && !fi.IsDir() {
				if strings.HasPrefix(name, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
					if serveGzip(w, r, root, name) {
						return
					}
				}
				files.ServeHTTP(w, r)
				return
			}
			// A missing file with an extension is a real 404, not a route.
			if path.Ext(name) != "" {
				http.NotFound(w, r)
				return
			}
		}
		index, err := fs.ReadFile(root, "index.html")
		if err != nil {
			http.Error(w, "前端尚未建置：請先在 web/ 執行 vp build", http.StatusServiceUnavailable)
			return
		}
		if p := preview(r); p != nil {
			index = withPreview(index, p)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(index)
	})
}

const siteName = "hako"

// manifestLink names the web app's manifest, whose start is /.
var manifestLink = []byte(`<link rel="manifest" href="/manifest.json" />`)

// withPreview puts p's Open Graph tags into index's head, and its title in
// place of the site's. It drops the web app's manifest, so a visitor who
// adds a share link to an iPhone's home screen gets that link, not hako's
// login page.
func withPreview(index []byte, p *Preview) []byte {
	index = bytes.Replace(index, manifestLink, nil, 1)
	title := p.Title
	if title == "" {
		title = siteName
	}
	var b strings.Builder
	meta := func(attr, key, value string) {
		if value != "" {
			b.WriteString(`<meta ` + attr + `="` + key + `" content="` + html.EscapeString(value) + `" />`)
		}
	}
	meta("name", "robots", "noindex")
	meta("property", "og:site_name", siteName)
	meta("property", "og:type", "website")
	meta("property", "og:title", title)
	meta("property", "og:description", p.Description)
	meta("property", "og:url", p.URL)
	meta("property", "og:image", p.Image)
	// The picture large, under the title, when there is one.
	card := "summary"
	if p.Image != "" {
		card = "summary_large_image"
	}
	meta("name", "twitter:card", card)
	b.WriteString("</head>")
	out := bytes.Replace(index, []byte("</head>"), []byte(b.String()), 1)
	return bytes.Replace(out, []byte("<title>"+siteName+"</title>"), []byte("<title>"+html.EscapeString(title)+"</title>"), 1)
}

// compressible are the kinds of asset worth gzipping, with their types:
// the type cannot be sniffed from gzipped bytes. woff2 is compressed already.
var compressible = map[string]string{
	".js":   "text/javascript; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".wasm": "application/wasm",
	".ttf":  "font/ttf",
	".svg":  "image/svg+xml",
	".json": "application/json",
}

type gzipped struct {
	once sync.Once
	data []byte // nil when gzip does not make it smaller
}

// gzips holds each asset gzipped, made on first request: embedded files
// never change while the server runs.
var gzips sync.Map

// serveGzip answers with the gzipped asset when the browser takes gzip and
// it is smaller. It reports whether it answered.
func serveGzip(w http.ResponseWriter, r *http.Request, root fs.FS, name string) bool {
	ctype, ok := compressible[path.Ext(name)]
	if !ok {
		return false
	}
	w.Header().Add("Vary", "Accept-Encoding")
	if !httpgzip.Accepts(r.Header.Get("Accept-Encoding")) {
		return false
	}
	v, _ := gzips.LoadOrStore(name, &gzipped{})
	g := v.(*gzipped)
	g.once.Do(func() {
		raw, err := fs.ReadFile(root, name)
		if err != nil {
			return
		}
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		if _, err := zw.Write(raw); err != nil || zw.Close() != nil || buf.Len() >= len(raw) {
			return
		}
		g.data = buf.Bytes()
	})
	if g.data == nil {
		return false
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Encoding", "gzip")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(g.data))
	return true
}
