package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDownloadLog(t *testing.T) {
	var l downloadLog
	now := time.Unix(1_700_000_000, 0)
	if !l.first("x", "a", now) {
		t.Fatal("a first download was not counted")
	}
	if l.first("x", "a", now.Add(downloadAgain-time.Second)) {
		t.Fatal("the same download soon after was counted again")
	}
	if !l.first("x", "b", now) {
		t.Fatal("another download was not counted")
	}
	if !l.first("x", "a", now.Add(downloadAgain)) {
		t.Fatal("the same download later was not counted")
	}

	// Full for one address, its new download waits until old ones are
	// forgotten; another address's is still counted.
	var full downloadLog
	for i := range maxDownloadsPerSender {
		full.first("x", fmt.Sprint(i), now)
	}
	if full.first("x", "new", now.Add(time.Minute)) {
		t.Fatal("counted past the limit")
	}
	if !full.first("y", "new", now.Add(time.Minute)) {
		t.Fatal("another address was held up")
	}
	if !full.first("x", "new", now.Add(downloadAgain)) || len(full.last) != 2 || full.perSender["x"] != 1 {
		t.Fatalf("old downloads not forgotten: %d kept, %v", len(full.last), full.perSender)
	}
}

// A download counts when what goes out holds the file's start, however the
// ranges are asked for; a resume or a one-byte probe does not.
func TestDownloadCounted(t *testing.T) {
	body := strings.Repeat("x", 1000)
	for rng, want := range map[string]bool{
		"":             true,
		"bytes=0-":     true,
		"bytes=0-0,1-": true,
		"bytes=0-0":    false,
		"bytes=500-":   false,
	} {
		counted := false
		rec := httptest.NewRecorder()
		w := &downloadWriter{ResponseWriter: rec, started: func() { counted = true }}
		r := httptest.NewRequest(http.MethodGet, "/f", nil)
		if rng != "" {
			r.Header.Set("Range", rng)
		}
		http.ServeContent(w, r, "f", time.Time{}, strings.NewReader(body))
		if counted != want {
			t.Errorf("Range %q: counted %v, want %v (status %d)", rng, counted, want, rec.Code)
		}
	}
}
