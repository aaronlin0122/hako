package app

import (
	"net/http"
	"strings"
	"testing"
)

func TestFFmpegStatusWhereHakoDoesNotManageIt(t *testing.T) {
	h := newHandler(t, nil)
	admin := setupAdmin(t, h)

	w := admin.do("GET", "/api/admin/ffmpeg", nil)
	expect(t, w, http.StatusOK)
	if body := w.Body.String(); !strings.Contains(body, `"managed":false`) || !strings.Contains(body, `"state":"missing"`) {
		t.Fatalf("ffmpeg: %s", body)
	}
	w = admin.do("POST", "/api/admin/ffmpeg/update", nil)
	expect(t, w, http.StatusConflict)
	if !strings.Contains(w.Body.String(), `"code":"ffmpeg_not_managed"`) {
		t.Fatalf("update: %s", w.Body.String())
	}
	expect(t, (&client{t: t, h: h, remote: public, cookie: admin.cookie}).do("GET", "/api/admin/ffmpeg", nil),
		http.StatusForbidden)
}
