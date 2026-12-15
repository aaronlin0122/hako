package app

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// A folder of songs tagged 音樂 where it is becomes an album: its tracks
// play for those whose roles grant music, in the order their names give,
// and go into their own playlists.
func TestMusic(t *testing.T) {
	h := Handler(newDeps(t, nil))
	admin := setupAdmin(t, h)
	root := decode[struct{ Root string }](t, admin.do("GET", "/api/admin/library", nil)).Root
	dir := filepath.Join(root, "音樂", "星之歌")
	if err := os.MkdirAll(filepath.Join(dir, "CD2"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"10 終曲.mp3": "ten", "2 - 序曲.mp3": "two", "CD2/01. 再見.flac": "disc2", "cover.jpg": "jpg", "notes.txt": "x",
	} {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w := admin.do("POST", "/api/files/tag", map[string]any{"path": "音樂/星之歌", "tag": "music"})
	expect(t, w, http.StatusOK)
	id := decode[struct{ ItemID int64 }](t, w).ItemID

	type track struct {
		ID           int64
		Title, Path  string
		Disc, Number int
	}
	type album struct {
		ID         int64
		Title      string
		TrackCount int
		Tracks     []track
	}
	a := decode[album](t, admin.do("GET", fmt.Sprintf("/api/music/albums/%d", id), nil))
	if a.Title != "星之歌" || len(a.Tracks) != 3 {
		t.Fatalf("album: %+v", a)
	}
	for i, want := range []string{"序曲", "終曲", "再見"} {
		if a.Tracks[i].Title != want {
			t.Fatalf("track %d: %+v", i, a.Tracks)
		}
	}
	// The folder shows as the album in the file browser.
	l := decode[struct{ Entries []struct{ Name, Tag string } }](t, admin.do("GET", "/api/files?path="+urlPath("音樂"), nil))
	if len(l.Entries) != 1 || l.Entries[0].Tag != "music" {
		t.Fatalf("listing: %+v", l)
	}

	w = admin.do("GET", fmt.Sprintf("/api/music/tracks/%d/audio", a.Tracks[0].ID), nil)
	expect(t, w, http.StatusOK)
	if w.Body.String() != "two" || w.Header().Get("Content-Type") != "audio/mpeg" {
		t.Fatalf("audio: %q %q", w.Body.String(), w.Header().Get("Content-Type"))
	}
	expect(t, admin.do("GET", fmt.Sprintf("/api/music/albums/%d/cover", id), nil), http.StatusOK)

	// A friend without music sees nothing; one with 瀏覽 plays but does not save.
	friend := inviteFriend(t, h, admin, "mei", false)
	expect(t, friend.do("GET", fmt.Sprintf("/api/music/albums/%d", id), nil), http.StatusForbidden)
	users := decode[[]struct {
		ID       int64
		Username string
	}](t, admin.do("GET", "/api/admin/users", nil))
	for _, u := range users {
		if u.Username == "mei" {
			expect(t, admin.do("PUT", fmt.Sprintf("/api/admin/users/%d/roles", u.ID),
				map[string]any{"roles": roleOf(t, admin, map[string]any{"music": "view"})}), http.StatusOK)
		}
	}
	if l := decode[[]album](t, friend.do("GET", "/api/music/albums", nil)); len(l) != 1 || l[0].TrackCount != 3 {
		t.Fatalf("friend albums: %+v", l)
	}
	expect(t, friend.do("GET", fmt.Sprintf("/api/music/tracks/%d/audio", a.Tracks[1].ID), nil), http.StatusOK)
	expect(t, friend.do("GET", fmt.Sprintf("/api/music/tracks/%d/download", a.Tracks[1].ID), nil), http.StatusForbidden)
	expect(t, admin.do("GET", fmt.Sprintf("/api/music/tracks/%d/download", a.Tracks[1].ID), nil), http.StatusOK)

	// Playlists are each person's own.
	w = friend.do("POST", "/api/music/playlists", map[string]any{"name": "通勤"})
	expect(t, w, http.StatusCreated)
	pl := decode[struct{ ID int64 }](t, w).ID
	w = friend.do("PUT", fmt.Sprintf("/api/music/playlists/%d", pl), map[string]any{"name": "通勤",
		"tracks": []int64{a.Tracks[2].ID, a.Tracks[0].ID, a.Tracks[2].ID}})
	expect(t, w, http.StatusOK)
	got := decode[struct{ Tracks []track }](t, w).Tracks
	if len(got) != 3 || got[0].Title != "再見" || got[1].Title != "序曲" {
		t.Fatalf("playlist: %+v", got)
	}
	expect(t, admin.do("GET", fmt.Sprintf("/api/music/playlists/%d", pl), nil), http.StatusNotFound)
	expect(t, friend.do("PUT", fmt.Sprintf("/api/music/playlists/%d", pl), map[string]any{"name": "x", "tracks": []int64{999}}),
		http.StatusNotFound)

	w = friend.do("POST", fmt.Sprintf("/api/music/playlists/%d/tracks", pl), map[string]any{"tracks": []int64{a.Tracks[1].ID}})
	expect(t, w, http.StatusOK)
	if got := decode[struct{ Tracks []track }](t, w).Tracks; len(got) != 4 || got[3].Title != "終曲" {
		t.Fatalf("added: %+v", got)
	}

	// R18 albums are hidden from those without R18, also in playlists.
	expect(t, admin.do("PUT", fmt.Sprintf("/api/music/albums/%d", id), map[string]any{"title": "星之歌", "artist": "某人", "r18": true}),
		http.StatusOK)
	if l := decode[[]album](t, friend.do("GET", "/api/music/albums", nil)); len(l) != 0 {
		t.Fatalf("r18 album shown: %+v", l)
	}
	if got := decode[struct{ Tracks []track }](t, friend.do("GET", fmt.Sprintf("/api/music/playlists/%d", pl), nil)).Tracks; len(got) != 0 {
		t.Fatalf("r18 tracks in playlist: %+v", got)
	}
	expect(t, friend.do("GET", fmt.Sprintf("/api/music/tracks/%d/audio", a.Tracks[1].ID), nil), http.StatusNotFound)
	// Changing the playlist keeps what the friend no longer sees.
	expect(t, friend.do("PUT", fmt.Sprintf("/api/music/playlists/%d", pl), map[string]any{"name": "上學", "tracks": []int64{}}),
		http.StatusOK)
	expect(t, admin.do("PUT", fmt.Sprintf("/api/music/albums/%d", id), map[string]any{"title": "星之歌", "artist": "某人", "r18": false}),
		http.StatusOK)
	if got := decode[struct{ Tracks []track }](t, friend.do("GET", fmt.Sprintf("/api/music/playlists/%d", pl), nil)).Tracks; len(got) != 4 {
		t.Fatalf("hidden tracks lost: %+v", got)
	}

	// Untagging keeps the files and ends the album.
	expect(t, admin.do("POST", "/api/files/untag", map[string]any{"path": "音樂/星之歌"}), http.StatusNoContent)
	expect(t, admin.do("GET", fmt.Sprintf("/api/music/albums/%d", id), nil), http.StatusNotFound)
	if _, err := os.Stat(filepath.Join(dir, "2 - 序曲.mp3")); err != nil {
		t.Fatal(err)
	}
}
