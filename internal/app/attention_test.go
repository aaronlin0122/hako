package app

import (
	"net/http"
	"os"
	"testing"
)

func TestAttentionAndJobs(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)

	// Free space depends on the machine running the test, so low-space
	// warnings are left out.
	kinds := func() []string {
		t.Helper()
		w := admin.do("GET", "/api/admin/attention", nil)
		expect(t, w, http.StatusOK)
		var out []string
		for _, it := range decode[struct{ Items []struct{ Kind string } }](t, w).Items {
			if it.Kind != "library_low_space" && it.Kind != "data_low_space" {
				out = append(out, it.Kind)
			}
		}
		return out
	}
	if got := kinds(); len(got) != 1 || got[0] != "backup_off" {
		t.Fatalf("attention = %v", got)
	}
	expect(t, admin.do("PUT", "/api/admin/backup", map[string]string{"dir": t.TempDir()}), http.StatusOK)
	if got := kinds(); len(got) != 0 {
		t.Fatalf("attention with backups on = %v", got)
	}

	// A library drive that is not plugged in.
	lib := decode[struct{ Root string }](t, admin.do("GET", "/api/admin/library", nil))
	if err := os.RemoveAll(lib.Root); err != nil {
		t.Fatal(err)
	}
	if got := kinds(); len(got) != 1 || got[0] != "library_missing" {
		t.Fatalf("attention without the library = %v", got)
	}
	if !decode[struct{ Missing bool }](t, admin.do("GET", "/api/admin/library", nil)).Missing {
		t.Fatal("library should be missing")
	}

	w := admin.do("GET", "/api/admin/jobs", nil)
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
