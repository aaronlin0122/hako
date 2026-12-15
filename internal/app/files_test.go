package app

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// A friend who may upload sees their own folder as their library: their
// uploads in it, and what their roles let them do there, nothing outside.
func TestOwnFolder(t *testing.T) {
	h := Handler(newDeps(t, nil))
	admin := setupAdmin(t, h)
	friend := inviteFriend(t, h, admin, "mei", false)
	expect(t, friend.do("GET", "/api/me/files", nil), http.StatusForbidden)

	users := decode[[]struct {
		ID       int64
		Username string
	}](t, admin.do("GET", "/api/admin/users", nil))
	var meiID int64
	for _, u := range users {
		if u.Username == "mei" {
			meiID = u.ID
		}
	}
	give := func(p map[string]any) {
		p["canUpload"], p["uploadQuotaBytes"] = true, 1<<20
		expect(t, admin.do("PUT", fmt.Sprintf("/api/admin/users/%d/roles", meiID), map[string]any{"roles": roleOf(t, admin, p)}),
			http.StatusOK)
	}
	give(map[string]any{"resources": "download"})

	w := friend.do("POST", "/api/resources", map[string]any{"title": "好書", "category": "book", "description": "", "note": "", "r18": false})
	expect(t, w, http.StatusCreated)
	id := decode[struct{ ID int64 }](t, w).ID
	w = friend.do("POST", fmt.Sprintf("/api/resources/%d/uploads", id), map[string]any{"name": "a.txt", "size": 2})
	expect(t, w, http.StatusOK)
	up := decode[struct{ ID int64 }](t, w).ID
	expect(t, friend.do("PUT", fmt.Sprintf("/api/resources/%d/uploads/%d?offset=0", id, up), rawBody("hi")), http.StatusOK)

	// The upload is in the friend's folder, seen from it and by the admin.
	type listing struct {
		Path    string
		Entries []struct {
			Name, Path, Tag string
			Locked          bool
		}
	}
	l := decode[listing](t, friend.do("GET", "/api/me/files", nil))
	if l.Path != "" || len(l.Entries) != 1 || l.Entries[0].Path != "好書" || l.Entries[0].Tag != "general" {
		t.Fatalf("own folder: %+v", l)
	}
	if l := decode[listing](t, admin.do("GET", "/api/files?path="+urlPath("好友/mei"), nil)); len(l.Entries) != 1 {
		t.Fatalf("admin sees: %+v", l)
	}
	w = friend.do("GET", "/api/me/files/download?path="+urlPath("好書/a.txt"), nil)
	expect(t, w, http.StatusOK)
	if w.Body.String() != "hi" {
		t.Fatalf("download: %q", w.Body.String())
	}
	// Nothing outside it, nor hako's own folders.
	for _, bad := range []string{"..", "../..", "../mei2", ".hako"} {
		expect(t, friend.do("GET", "/api/me/files?path="+urlPath(bad), nil), http.StatusNotFound)
	}
	expect(t, friend.do("GET", "/api/files", nil), http.StatusForbidden)

	// Folders only with 整理資料夾, the trash only with 刪除到垃圾桶.
	expect(t, friend.do("POST", "/api/me/files/folders", map[string]string{"parent": "", "name": "書"}), http.StatusForbidden)
	expect(t, friend.do("POST", "/api/me/files/trash", map[string]any{"paths": []string{"好書"}}), http.StatusForbidden)
	give(map[string]any{"resources": "download", "canOrganize": true, "canTrash": true})
	w = friend.do("POST", "/api/me/files/folders", map[string]string{"parent": "", "name": "書"})
	expect(t, w, http.StatusCreated)
	if p := decode[struct{ Path string }](t, w).Path; p != "書" {
		t.Fatalf("made %q", p)
	}
	w = friend.do("POST", "/api/me/files/move", map[string]any{"paths": []string{"好書"}, "to": "書"})
	expect(t, w, http.StatusOK)
	if p := decode[struct{ Paths []string }](t, w).Paths; len(p) != 1 || p[0] != "書/好書" {
		t.Fatalf("moved to %v", p)
	}
	expect(t, friend.do("POST", "/api/me/files/move", map[string]any{"paths": []string{"書"}, "to": ".."}), http.StatusNotFound)
	expect(t, friend.do("POST", "/api/me/files/rename", map[string]string{"path": "../mei", "name": "x"}), http.StatusNotFound)
	expect(t, friend.do("POST", "/api/me/files/trash", map[string]any{"paths": []string{"書"}}), http.StatusNoContent)
	if l := decode[listing](t, friend.do("GET", "/api/me/files", nil)); len(l.Entries) != 0 {
		t.Fatalf("after trash: %+v", l)
	}
	expect(t, friend.do("GET", fmt.Sprintf("/api/resources/%d", id), nil), http.StatusNotFound)
}

func urlPath(p string) string {
	return strings.ReplaceAll(strings.ReplaceAll(p, "/", "%2F"), " ", "%20")
}
