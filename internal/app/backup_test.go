package app

import (
	"net/http"
	"testing"
)

func TestBackupAPI(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)

	// Nothing to back up into yet.
	expect(t, admin.do("POST", "/api/admin/backup/run", nil), http.StatusConflict)
	expect(t, admin.do("PUT", "/api/admin/backup", map[string]string{"dir": "relative"}), http.StatusUnprocessableEntity)

	dir := t.TempDir()
	w := admin.do("PUT", "/api/admin/backup", map[string]string{"dir": dir})
	expect(t, w, http.StatusOK)
	if b := decode[struct{ Dir string }](t, w); b.Dir != dir {
		t.Fatalf("dir = %q", b.Dir)
	}
	w = admin.do("POST", "/api/admin/backup/run", nil)
	expect(t, w, http.StatusOK)
	got := decode[struct {
		Copies []struct{ Kind string }
	}](t, w)
	if len(got.Copies) != 1 || got.Copies[0].Kind != "manual" {
		t.Fatalf("copies = %+v", got.Copies)
	}

	// Admin only.
	friend := inviteFriend(t, h, admin, "mei", true)
	expect(t, friend.do("GET", "/api/admin/backup", nil), http.StatusForbidden)
}
