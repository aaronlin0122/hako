package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"
)

func TestStreamZipFails(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	os.WriteFile(file, []byte("a"), 0o644)

	// A file that is gone fails it before anything is sent.
	if _, err := streamZip("t", []zipEntry{{file, "a.txt"}, {filepath.Join(dir, "gone"), "gone"}}, func() {}); err == nil {
		t.Fatal("a missing file is not refused")
	}

	// One that cannot be read partway breaks the connection, so the
	// browser does not take what came as the whole ZIP.
	z, err := streamZip("t", []zipEntry{{file, "a.txt"}, {dir, "folder"}}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if p := recover(); p == nil || !errors.Is(p.(error), http.ErrAbortHandler) {
			t.Fatalf("recovered %v", p)
		}
	}()
	z.Body(humatest.NewContext(nil, httptest.NewRequest(http.MethodGet, "/", nil), httptest.NewRecorder()))
	t.Fatal("the ZIP ended as if whole")
}

func TestZipHeadNotCounted(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.txt")
	os.WriteFile(file, []byte("a"), 0o644)
	counted := 0
	z, err := streamZip("t", []zipEntry{{file, "a.txt"}}, func() { counted++ })
	if err != nil {
		t.Fatal(err)
	}
	head := httptest.NewRecorder()
	z.Body(humatest.NewContext(nil, httptest.NewRequest(http.MethodHead, "/", nil), head))
	if counted != 0 || head.Body.Len() != 0 {
		t.Fatalf("HEAD: counted %d, sent %d bytes", counted, head.Body.Len())
	}
	z.Body(humatest.NewContext(nil, httptest.NewRequest(http.MethodGet, "/", nil), httptest.NewRecorder()))
	if counted != 1 {
		t.Fatalf("GET counted %d", counted)
	}
}
