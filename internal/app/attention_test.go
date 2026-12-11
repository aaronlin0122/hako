package app

import (
	"net/http"
	"testing"
)

func TestAttentionAndJobs(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)

	type items struct {
		Items []struct{ Kind string }
	}
	w := admin.do("GET", "/api/admin/attention", nil)
	expect(t, w, http.StatusOK)
	if got := decode[items](t, w); len(got.Items) != 1 || got.Items[0].Kind != "backup_off" {
		t.Fatalf("attention = %+v", got)
	}
	expect(t, admin.do("PUT", "/api/admin/backup", map[string]string{"dir": t.TempDir()}), http.StatusOK)
	w = admin.do("GET", "/api/admin/attention", nil)
	if got := decode[items](t, w); len(got.Items) != 0 {
		t.Fatalf("attention with backups on = %+v", got)
	}

	w = admin.do("GET", "/api/admin/jobs", nil)
	expect(t, w, http.StatusOK)
	if got := decode[struct{ Jobs []struct{ ID int64 } }](t, w); got.Jobs == nil {
		t.Fatal("jobs should be a list")
	}
	expect(t, admin.do("POST", "/api/admin/jobs/999/retry", nil), http.StatusNotFound)
	expect(t, admin.do("DELETE", "/api/admin/jobs/999", nil), http.StatusNotFound)

	friend := inviteFriend(t, h, admin, "mei", true)
	expect(t, friend.do("GET", "/api/admin/attention", nil), http.StatusForbidden)
	expect(t, friend.do("GET", "/api/admin/jobs", nil), http.StatusForbidden)
}
