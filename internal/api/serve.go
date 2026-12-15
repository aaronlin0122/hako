package api

import (
	"compress/gzip"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/aaronlin0122/hako/internal/httpgzip"
)

func binaryResponse(contentType string) map[string]*huma.Response {
	return map[string]*huma.Response{
		"200": {Description: "The file", Content: map[string]*huma.MediaType{contentType: {}}},
	}
}

func videoType(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mkv":
		return "video/x-matroska"
	}
	return "application/octet-stream"
}

// serveFile streams a file with Range and If-Modified-Since support.
func serveFile(path, contentType, cacheControl string) *huma.StreamResponse {
	return &huma.StreamResponse{Body: func(ctx huma.Context) {
		r, w := humago.Unwrap(ctx)
		sendFile(w, r, path, contentType, cacheControl)
	}}
}

func sendFile(w http.ResponseWriter, r *http.Request, path, contentType, cacheControl string) {
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", cacheControl)
	w, done := stallGuard(w)
	defer done()
	http.ServeContent(w, r, filepath.Base(path), fi.ModTime(), f)
}

// StallGuarded serves h with stallGuard round each answer: the web app's
// files, megabytes of fonts among them, to a reader that stops taking them.
func StallGuarded(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w, done := stallGuard(w)
		defer done()
		h.ServeHTTP(w, r)
	})
}

// stallGuard ends an answer that its reader stops taking for stallWait:
// a download paused on a phone put away would otherwise hold its file
// open, which Windows will not then move or delete, until TCP gives up,
// which may be never. done clears the deadline, for the next answer on
// the connection.
func stallGuard(w http.ResponseWriter) (http.ResponseWriter, func()) {
	rc := http.NewResponseController(w)
	s := &stallWriter{ResponseWriter: w, rc: rc}
	if s.renew() != nil {
		return w, func() {}
	}
	return s, func() { _ = rc.SetWriteDeadline(time.Time{}) }
}

// stallWriter keeps the write deadline stallWait ahead while bytes go.
type stallWriter struct {
	http.ResponseWriter
	rc *http.ResponseController
}

func (s *stallWriter) renew() error {
	return s.rc.SetWriteDeadline(time.Now().Add(stallWait))
}

func (s *stallWriter) Write(b []byte) (int, error) {
	_ = s.renew()
	return s.ResponseWriter.Write(b)
}

// stallChunk is how much of a file goes out per deadline: at the slowest
// a download goes on with, it is sent well within stallWait.
const stallChunk = 4 << 20

// ReadFrom keeps the server's own copy (sendfile) for a file's bytes, in
// pieces, the deadline renewed before each.
func (s *stallWriter) ReadFrom(src io.Reader) (int64, error) {
	rf, ok := s.ResponseWriter.(io.ReaderFrom)
	if !ok {
		return io.Copy(struct{ io.Writer }{s}, src)
	}
	// A range comes as a LimitedReader round the file: one level is what
	// sendfile looks through, so the pieces are cut from it, not round it.
	lr, ok := src.(*io.LimitedReader)
	if !ok {
		lr = &io.LimitedReader{R: src, N: 1<<63 - 1}
	}
	var total int64
	for lr.N > 0 {
		_ = s.renew()
		piece := &io.LimitedReader{R: lr.R, N: min(lr.N, stallChunk)}
		n, err := rf.ReadFrom(piece)
		total += n
		lr.N -= n
		if err != nil {
			return total, err
		}
		if piece.N > 0 {
			return total, nil // the file ended first
		}
	}
	return total, nil
}

func (s *stallWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// serveDownload sends a file to be saved as name, calling started when
// what goes out begins at its first byte: a whole file, one range from the
// start, or several ranges at once (no browser asks for those; asked for,
// they can carry the whole file). A resumed download is not counted again,
// nor is a HEAD or a one-byte probe.
func serveDownload(path, name string, started func()) *huma.StreamResponse {
	return &huma.StreamResponse{Body: func(ctx huma.Context) {
		r, w := humago.Unwrap(ctx)
		w.Header().Set("Content-Disposition", attachment(name))
		if r.Method == http.MethodGet {
			w = &downloadWriter{ResponseWriter: w, started: started}
		}
		sendFile(w, r, path, "application/octet-stream", "private, no-cache")
	}}
}

// downloadWriter calls started once if the answer holds the file's start.
type downloadWriter struct {
	http.ResponseWriter
	started func()
	written bool
}

func (d *downloadWriter) WriteHeader(code int) {
	if !d.written {
		d.written = true
		h := d.ResponseWriter.Header()
		rng := h.Get("Content-Range")
		if code == http.StatusOK || (code == http.StatusPartialContent &&
			(strings.HasPrefix(rng, "bytes 0-") && !strings.HasPrefix(rng, "bytes 0-0/") ||
				strings.HasPrefix(h.Get("Content-Type"), "multipart/byteranges"))) {
			d.started()
		}
	}
	d.ResponseWriter.WriteHeader(code)
}

func (d *downloadWriter) Write(b []byte) (int, error) {
	if !d.written {
		d.WriteHeader(http.StatusOK)
	}
	return d.ResponseWriter.Write(b)
}

// ReadFrom keeps the server's own copy (sendfile) for the file's bytes.
func (d *downloadWriter) ReadFrom(src io.Reader) (int64, error) {
	if !d.written {
		d.WriteHeader(http.StatusOK)
	}
	if rf, ok := d.ResponseWriter.(io.ReaderFrom); ok {
		return rf.ReadFrom(src)
	}
	return io.Copy(d.ResponseWriter, src)
}

func (d *downloadWriter) Unwrap() http.ResponseWriter { return d.ResponseWriter }

// serveGzipped is serveFile for subtitles and fonts, which shrink by half
// or more and can run to megabytes: a browser that takes gzip gets the file
// gzipped as it is read. Gzipped answers are whole files; a range request
// gets the plain file.
func serveGzipped(path, contentType, cacheControl string) *huma.StreamResponse {
	plain := serveFile(path, contentType, cacheControl)
	return &huma.StreamResponse{Body: func(ctx huma.Context) {
		r, w := humago.Unwrap(ctx)
		w.Header().Add("Vary", "Accept-Encoding")
		if r.Header.Get("Range") != "" || !httpgzip.Accepts(r.Header.Get("Accept-Encoding")) {
			plain.Body(ctx)
			return
		}
		f, err := os.Open(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		modified := fi.ModTime().UTC().Truncate(time.Second)
		if since, err := http.ParseTime(r.Header.Get("If-Modified-Since")); err == nil && !modified.After(since) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", cacheControl)
		w.Header().Set("Last-Modified", modified.Format(http.TimeFormat))
		w.Header().Set("Content-Encoding", "gzip")
		if r.Method == http.MethodHead {
			return
		}
		// BestSpeed: a font runs to tens of megabytes and is zipped again
		// for each viewer; the default level costs several times the CPU
		// for a few percent less.
		zw, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
		if _, err := io.Copy(zw, f); err != nil {
			return
		}
		zw.Close()
	}}
}
