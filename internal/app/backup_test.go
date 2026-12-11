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

	expect(t, friend.do("POST", "/api/admin/backup/restore", map[string]string{"name": "x"}), http.StatusForbidden)

	// A restore waits for the next start; this test server cannot restart.
	got2 := decode[struct{ Copies []struct{ Name string } }](t, admin.do("GET", "/api/admin/backup", nil))
	expect(t, admin.do("POST", "/api/admin/backup/restore", map[string]string{"name": "2020-01-01_000000-daily"}),
		http.StatusNotFound)
	w = admin.do("POST", "/api/admin/backup/restore", map[string]string{"name": got2.Copies[0].Name})
	expect(t, w, http.StatusOK)
	if decode[struct{ Restarting bool }](t, w).Restarting {
		t.Fatal("restarting without a way to")
	}
	if !decode[struct{ RestorePending bool }](t, admin.do("GET", "/api/admin/backup", nil)).RestorePending {
		t.Fatal("not pending")
	}
	expect(t, admin.do("DELETE", "/api/admin/backup/restore", nil), http.StatusNoContent)
	if decode[struct{ RestorePending bool }](t, admin.do("GET", "/api/admin/backup", nil)).RestorePending {
		t.Fatal("still pending")
	}
}
