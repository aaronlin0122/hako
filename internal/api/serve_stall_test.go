package api

import (
	"bytes"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// A file longer than a piece goes out whole, and a range of it as asked,
// through the pieces the stall guard cuts it into.
func TestSendFileInPieces(t *testing.T) {
	data := make([]byte, 2*stallChunk+12345)
	for i := range data {
		data[i] = byte(rand.IntN(256))
	}
	path := filepath.Join(t.TempDir(), "big.bin")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sendFile(w, r, path, "application/octet-stream", "no-cache")
	}))
	defer srv.Close()
	get := func(rng string) []byte {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
		if rng != "" {
			req.Header.Set("Range", rng)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for range 2 { // the second on the same connection, its deadline cleared
		if got := get(""); !bytes.Equal(got, data) {
			t.Fatalf("whole file: %d bytes, want %d", len(got), len(data))
		}
	}
	if got := get("bytes=100-" + "5000000"); !bytes.Equal(got, data[100:5000001]) {
		t.Fatalf("range: %d bytes", len(got))
	}
}
