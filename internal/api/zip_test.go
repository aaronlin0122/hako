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
	if _, err := streamZip("t", []zipEntry{{file, "a.txt"}, {filepath.Join(dir, "gone"), "gone"}}); err == nil {
		t.Fatal("a missing file is not refused")
	}

	// One that cannot be read partway breaks the connection, so the
	// browser does not take what came as the whole ZIP.
	z, err := streamZip("t", []zipEntry{{file, "a.txt"}, {dir, "folder"}})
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
