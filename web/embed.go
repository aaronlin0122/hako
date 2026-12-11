// Package web serves the built React app from web/dist, which is embedded
// into the hako executable. Run `vp build` in web/ before `go build`.
package web

import (
	"bytes"
	"compress/gzip"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed all:dist
var dist embed.FS

// Handler serves static files and falls back to index.html for client-side
// routes. Hashed files under /assets are cached for a year, and gzipped for
// browsers that take it: friends load them over Tailscale. index.html is
// revalidated on every load so new versions show up at once.
func Handler() http.Handler {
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
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(index)
	})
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
	if !acceptsGzip(r.Header.Get("Accept-Encoding")) {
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

// acceptsGzip reads an Accept-Encoding header: gzip with a weight above
// zero, or, when gzip is not named, * with one.
func acceptsGzip(header string) bool {
	gzipQ, anyQ := -1.0, -1.0
	for _, part := range strings.Split(header, ",") {
		fields := strings.Split(part, ";")
		coding := strings.ToLower(strings.TrimSpace(fields[0]))
		q := 1.0
		for _, f := range fields[1:] {
			k, v, _ := strings.Cut(strings.TrimSpace(f), "=")
			if strings.EqualFold(strings.TrimSpace(k), "q") {
				if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
					q = n
				}
			}
		}
		switch coding {
		case "gzip":
			gzipQ = q
		case "*":
			anyQ = q
		}
	}
	if gzipQ >= 0 {
		return gzipQ > 0
	}
	return anyQ > 0
}
