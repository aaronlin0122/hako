package app

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestInbox(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)
	friend := inviteFriend(t, h, admin, "mei", false)
	lib := decode[struct{ Root string }](t, admin.do("GET", "/api/admin/library", nil))
	if lib.Root == "" {
		t.Fatal("no library")
	}
	dropped := filepath.Join(lib.Root, "軟體", "新工具")
	if err := os.MkdirAll(dropped, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dropped, "setup.exe"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	expect(t, friend.do("GET", "/api/admin/inbox", nil), http.StatusForbidden)
	admin.remote = public
	expect(t, admin.do("GET", "/api/admin/inbox", nil), http.StatusForbidden)
	admin.remote = local
	w := admin.do("GET", "/api/admin/inbox", nil)
	expect(t, w, http.StatusOK)
	list := decode[struct {
		Entries []struct {
			Path, Source, Kind, Category string
		}
	}](t, w)
	if len(list.Entries) != 1 || list.Entries[0].Path != "軟體/新工具" || list.Entries[0].Category != "software" {
		t.Fatalf("inbox: %+v", list)
	}
	e := list.Entries[0]

	// It is already in the library, so it can only be moved in.
	w = admin.do("POST", "/api/admin/resources/preview", map[string]any{"source": e.Source})
	expect(t, w, http.StatusOK)
	if !decode[struct{ InLibrary bool }](t, w).InLibrary {
		t.Fatal("preview does not say it is in the library")
	}
	start := map[string]any{"source": e.Source, "mode": "link", "title": "新工具", "category": "software", "description": "", "r18": false}
	expect(t, admin.do("POST", "/api/admin/resources/import", start), http.StatusUnprocessableEntity)
	whole := map[string]any{"source": filepath.Join(lib.Root, "軟體"), "mode": "move", "title": "全部", "category": "other", "description": "", "r18": false}
	expect(t, admin.do("POST", "/api/admin/resources/import", whole), http.StatusUnprocessableEntity)

	expect(t, admin.do("PUT", "/api/admin/inbox/skipped", map[string]any{"path": "軟體/nothing", "skipped": true}), http.StatusNotFound)
	expect(t, admin.do("PUT", "/api/admin/inbox/skipped", map[string]any{"path": e.Path, "skipped": true}), http.StatusNoContent)
	w = admin.do("GET", "/api/admin/inbox", nil)
	if !decode[struct{ Entries []struct{ Skipped bool } }](t, w).Entries[0].Skipped {
		t.Fatal("not skipped")
	}
}
