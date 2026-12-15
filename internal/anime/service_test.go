package anime

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/bangumi"
	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/place"
	"github.com/aaronlin0122/hako/internal/secret"
	"github.com/aaronlin0122/hako/internal/tmdb"
)

type fixture struct {
	svc    *Service
	tmdb   *tmdb.Client
	db     *sql.DB
	runner *jobs.Runner
	root   string // library root
	src    string // where the admin's downloads are
	user   int64
}

// fakeBangumi serves subject 400602 with 4 episodes and a poster.
func fakeBangumi(t *testing.T) *bangumi.Client {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v0/subjects/400602":
			fmt.Fprintf(w, `{"id":400602,"name":"葬送のフリーレン","name_cn":"葬送的芙莉莲","summary":"旅途开始了。\n\n[简介原文]\n旅が始まる。",
				"date":"2023-09-29","eps":4,"images":{"medium":%q}}`, srv.URL+"/poster.jpg")
		case "/v0/episodes":
			var data []map[string]any
			for i := 1; i <= 4; i++ {
				// Bangumi's summaries are Simplified Chinese or the official site's Japanese.
				desc := map[int]string{1: " 勇者一行人凯旋归来。\n", 2: "フリーレンは旅に出る。"}[i]
				data = append(data, map[string]any{"id": i, "ep": i, "sort": i + 12, "name_cn": fmt.Sprintf("第%d话", i),
					"duration_seconds": 1440, "desc": desc})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "total": 4})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c := bangumi.New("test")
	c.BaseURL = srv.URL
	return c
}

const tmdbKey = "0123456789abcdef0123456789abcdef"

// fakeTMDB has Taiwan text for subject 400602: its title, summary and the
// first episode's title.
func fakeTMDB(t *testing.T) string {
	t.Helper()
	tw := func(name, overview string) map[string]any {
		return map[string]any{"translations": []map[string]any{{"iso_3166_1": "TW", "iso_639_1": "zh",
			"data": map[string]any{"name": name, "overview": overview}}}}
	}
	routes := map[string]any{
		"/configuration": map[string]any{},
		"/search/tv":     map[string]any{"results": []map[string]any{{"id": 1, "first_air_date": "2023-09-29"}}},
		"/tv/1": map[string]any{"seasons": []map[string]any{{"season_number": 1, "air_date": "2023-09-29"}},
			"translations": tw("葬送的芙莉蓮", "勇者一行人打倒魔王之後。")},
		"/tv/1/season/1": map[string]any{"episodes": []map[string]any{{"episode_number": 1, "name": "冒險的結束"}},
			"translations": tw("", "")},
		"/tv/1/images": map[string]any{
			"posters": []map[string]any{
				{"file_path": "/poster-en.jpg", "iso_639_1": "en", "vote_average": 9},
				{"file_path": "/poster-ja.jpg", "iso_639_1": "ja", "vote_average": 5},
			},
			"backdrops": []map[string]any{{"file_path": "/backdrop.jpg", "iso_639_1": nil, "vote_average": 5}},
		},
		"/tv/1/season/1/images": map[string]any{"posters": []any{}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if dir, file := filepath.Split(r.URL.Path); dir == "/w780/" || dir == "/w1280/" {
			_, _ = w.Write([]byte("tmdb " + file))
			return
		}
		body, ok := routes[r.URL.Path]
		if !ok || r.URL.Query().Get("api_key") != tmdbKey {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func (f *fixture) imageFiles(t *testing.T, id int64) (poster, backdrop string) {
	t.Helper()
	b, _ := os.ReadFile(f.svc.backdropPath(id))
	return readFile(t, f.svc.posterPath(id)), string(b)
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "hako.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	lib := library.NewService(conn)
	root := filepath.Join(dir, "Library")
	if _, err := lib.SetRoot(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	// 小明 may watch anime, not download it.
	res, err := conn.Exec(`INSERT INTO users (username, display_name, password_hash, role, created_at)
		VALUES ('ming', '小明', 'x', 'friend', 0)`)
	if err != nil {
		t.Fatal(err)
	}
	user, _ := res.LastInsertId()
	if _, err := conn.Exec(`UPDATE roles SET anime_access = 1, manga_access = 0, resources_access = 0 WHERE base`); err != nil {
		t.Fatal(err)
	}
	runner := jobs.New(conn)
	box, err := secret.OpenBox(dir)
	if err != nil {
		t.Fatal(err)
	}
	tm := tmdb.New(conn, box)
	tm.BaseURL = fakeTMDB(t)
	tm.ImageBaseURL = tm.BaseURL + "/"
	svc := NewService(conn, Options{Library: lib, Bangumi: fakeBangumi(t), Jobs: runner, TMDB: tm,
		PosterDir: filepath.Join(dir, "cache", "posters"), BackdropDir: filepath.Join(dir, "cache", "backdrops"),
		MediaDir: filepath.Join(dir, "cache", "media")})
	return &fixture{svc: svc, tmdb: tm, db: conn, runner: runner, root: root, src: filepath.Join(dir, "Downloads"), user: user}
}

func (f *fixture) runJobs(t *testing.T, id int64) *jobs.Job {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	// The runner is let finish before the next call starts one: left
	// running, it could take a queued job just as it stops and put it back
	// after the next runner has looked, which then waits a minute to look
	// again.
	// The last run may have stopped one midway, as a stop of hako would.
	if err := f.runner.Recover(ctx); err != nil {
		cancel()
		t.Fatal(err)
	}
	stopped := make(chan struct{})
	go func() { defer close(stopped); f.runner.Run(ctx) }()
	defer func() { cancel(); <-stopped }()
	deadline := time.Now().Add(60 * time.Second) // long, for analysis while other tests run too
	for time.Now().Before(deadline) {
		j, err := f.runner.Get(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if j.Status == jobs.Done || j.Status == jobs.Failed {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("job did not finish")
	return nil
}

func TestPreviewRecognisesEpisodes(t *testing.T) {
	f := newFixture(t)
	writeFile(t, filepath.Join(f.src, "[Group] Frieren - 01 [1080p].mp4"), "one")
	writeFile(t, filepath.Join(f.src, "[Group] Frieren - 01 [1080p].tc.ass"), "sub-tc")
	writeFile(t, filepath.Join(f.src, "[Group] Frieren - 01 [1080p].sc.ass"), "sub-sc")
	writeFile(t, filepath.Join(f.src, "[Group] Frieren - 14 [1080p].mkv"), "two") // sort 14 = ep 2
	writeFile(t, filepath.Join(f.src, "[Group] Frieren - 02v2 [1080p].mkv"), "two again")
	writeFile(t, filepath.Join(f.src, "[Group] Frieren [NCOP].mkv"), "op")
	writeFile(t, filepath.Join(f.src, "[Group] Frieren - 03 [1080p].mkv"), "three")
	writeFile(t, filepath.Join(f.src, "[Group] Frieren - 03v2 [1080p].mkv"), "three again")
	writeFile(t, filepath.Join(f.src, "notes.txt"), "not a video")

	p, err := f.svc.Preview(context.Background(), f.src, 400602, "葬送的芙莉蓮")
	if err != nil {
		t.Fatal(err)
	}
	if p.Folder != "動漫/葬送的芙莉蓮 (2023)" || p.Episodes != 4 || p.LastMode != place.ModeLink || !p.SameVolume {
		t.Fatalf("preview: %+v", p)
	}
	got := map[string]PreviewFile{}
	for _, file := range p.Files {
		got[filepath.Base(file.Source)] = file
	}
	if len(got) != 6 {
		t.Fatalf("found %d videos", len(got))
	}
	one := got["[Group] Frieren - 01 [1080p].mp4"]
	if one.Number != 1 || one.Skip || len(one.Subtitles) != 2 ||
		filepath.Base(one.Subtitles[0]) != "[Group] Frieren - 01 [1080p].tc.ass" ||
		filepath.Base(one.Subtitles[1]) != "[Group] Frieren - 01 [1080p].sc.ass" ||
		one.Target != "動漫/葬送的芙莉蓮 (2023)/Season 01/葬送的芙莉蓮 - S01E01.mp4" {
		t.Errorf("episode 1: %+v", one)
	}
	// Files are sorted by name, so "02v2" comes before "14".
	if two := got["[Group] Frieren - 02v2 [1080p].mkv"]; two.Number != 2 || two.Skip {
		t.Errorf("episode 2: %+v", two)
	}
	if dup := got["[Group] Frieren - 14 [1080p].mkv"]; dup.Number != 2 || !dup.Skip || dup.Reason != reasonDuplicate {
		t.Errorf("running-number duplicate: %+v", dup)
	}
	if op := got["[Group] Frieren [NCOP].mkv"]; !op.Skip || op.Reason != reasonExtra {
		t.Errorf("opening: %+v", op)
	}
	// The second revision, though "03" sorts first.
	if v1, v2 := got["[Group] Frieren - 03 [1080p].mkv"], got["[Group] Frieren - 03v2 [1080p].mkv"]; !v1.Skip || v2.Skip {
		t.Errorf("revisions: %+v %+v", v1, v2)
	}
	if p.TotalBytes != int64(len("one")+len("two again")+len("three again")) {
		t.Errorf("total bytes = %d", p.TotalBytes)
	}

	if _, err := f.svc.Preview(context.Background(), "relative/path", 400602, ""); !errors.Is(err, ErrSourceNotAbsolute) {
		t.Errorf("relative source: %v", err)
	}
	if _, err := f.svc.Preview(context.Background(), filepath.Join(f.src, "nope"), 400602, ""); !errors.Is(err, library.ErrSourceNotFound) {
		t.Errorf("missing source: %v", err)
	}
}

func TestImportThenWatch(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	ep1 := filepath.Join(f.src, "Frieren - 01.mp4")
	ep2 := filepath.Join(f.src, "Frieren - 02.mp4")
	sub1 := filepath.Join(f.src, "Frieren - 01.tc.ass")
	sub1sc := filepath.Join(f.src, "Frieren - 01.sc.ass")
	writeFile(t, sub1sc, "simplified")
	writeFile(t, ep1, "episode one")
	writeFile(t, ep2, "episode two")
	writeFile(t, sub1, "subtitle")

	workID, jobID, err := f.svc.StartImport(ctx, ImportRequest{
		SubjectID: 400602, Title: "葬送的芙莉蓮", Source: f.src, Mode: place.ModeCopy,
		Items: []ImportItem{{Source: ep1, Number: 1, Subtitles: []string{sub1, sub1sc}}, {Source: ep2, Number: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if j := f.runJobs(t, jobID); j.Status != jobs.Done || j.DoneUnits != j.TotalUnits || j.TotalUnits != 22 {
		t.Fatalf("job: %+v", j)
	}
	dir := filepath.Join(f.root, library.AnimeDir, "葬送的芙莉蓮 (2023)", "Season 01")
	if readFile(t, filepath.Join(dir, "葬送的芙莉蓮 - S01E01.mp4")) != "episode one" ||
		readFile(t, filepath.Join(dir, "葬送的芙莉蓮 - S01E01.tc.ass")) != "subtitle" ||
		readFile(t, filepath.Join(dir, "葬送的芙莉蓮 - S01E01.sc.ass")) != "simplified" {
		t.Fatal("files not in the library")
	}
	if readFile(t, ep1) != "episode one" {
		t.Fatal("copy removed the source")
	}
	var ep1ID int64
	if err := f.db.QueryRow(`SELECT id FROM episodes WHERE number = 1`).Scan(&ep1ID); err != nil {
		t.Fatal(err)
	}
	pb, err := f.svc.Playback(ctx, ep1ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pb.Subtitles) != 2 || pb.Subtitles[0].ID != "f0" || pb.Subtitles[0].Script != "traditional" ||
		!pb.Subtitles[0].Default || pb.Subtitles[1].Script != "simplified" || pb.Subtitles[1].Number != 2 {
		t.Errorf("subtitle tracks: %+v", pb.Subtitles)
	}
	if path, err := f.svc.SubtitleFile(ctx, ep1ID, "f1"); err != nil || !strings.Contains(readFile(t, path), "simplified") {
		t.Errorf("second subtitle file: %q %v", path, err)
	}
	if _, err := f.svc.SubtitleFile(ctx, ep1ID, "f2"); !errors.Is(err, ErrNoSuchTrack) {
		t.Errorf("a file that is not there: %v", err)
	}
	// A track in Traditional characters, made from any of them.
	if path, err := f.svc.SubtitleFile(ctx, ep1ID, "f1t"); err != nil || !strings.HasSuffix(path, "-traditional.ass") ||
		readFile(t, path) != "simplified" {
		t.Errorf("subtitle in Traditional characters: %q %v", path, err)
	}
	if _, err := f.svc.SubtitleFile(ctx, ep1ID, "f1tt"); !errors.Is(err, ErrNoSuchTrack) {
		t.Errorf("converted twice: %v", err)
	}
	for _, other := range []string{"f01", "f+1", "x1", "f", ""} {
		if _, err := f.svc.SubtitleFile(ctx, ep1ID, other); !errors.Is(err, ErrNoSuchTrack) {
			t.Errorf("%q: %v", other, err)
		}
	}

	// Subtitles put beside the videos later, or taken away, are found when
	// the work is analysed again (Reanalyze, which needs ffmpeg).
	writeFile(t, filepath.Join(dir, "葬送的芙莉蓮 - S01E02.cht.srt"), "later")
	writeFile(t, filepath.Join(dir, "葬送的芙莉蓮 - S01E020.ass"), "another episode's")
	if err := os.Remove(filepath.Join(dir, "葬送的芙莉蓮 - S01E01.sc.ass")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "葬送的芙莉蓮 - S01E02.5.sc.ass"), "episode 2.5's")
	if err := f.svc.findSubtitles(ctx, workID); err != nil {
		t.Fatal(err)
	}
	subsOf := func(number int) []string {
		t.Helper()
		rows, err := f.db.Query(`SELECT s.path FROM episode_subtitles s JOIN episodes e ON e.id = s.episode_id
			WHERE e.number = ? ORDER BY s.position`, number)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var p string
			_ = rows.Scan(&p)
			out = append(out, filepath.Base(p))
		}
		return out
	}
	if got := subsOf(1); len(got) != 1 || got[0] != "葬送的芙莉蓮 - S01E01.tc.ass" {
		t.Errorf("episode 1 subtitles: %v", got)
	}
	if got := subsOf(2); len(got) != 1 || got[0] != "葬送的芙莉蓮 - S01E02.cht.srt" {
		t.Errorf("episode 2 subtitles: %v", got)
	}
	if f.svc.lastMode(ctx) != place.ModeCopy {
		t.Error("mode not remembered")
	}

	// Importing again offers only what is missing.
	p, err := f.svc.Preview(ctx, f.src, 400602, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range p.Files {
		if !file.Skip || file.Reason != reasonAlreadyHave {
			t.Errorf("re-import: %+v", file)
		}
	}
	if p.WorkID != workID || p.Folder != "動漫/葬送的芙莉蓮 (2023)" {
		t.Errorf("re-import work: %d %q", p.WorkID, p.Folder)
	}

	home, err := f.svc.Home(ctx, f.user, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(home.Shelves) != 1 || home.Shelves[0].Key != "2023-10" || home.Shelves[0].Works[0].Available != 2 ||
		home.Shelves[0].Works[0].Total != 4 || home.Shelves[0].Works[0].Started || len(home.Continue) != 0 {
		t.Fatalf("home: %+v", home)
	}
	if len(home.Recent) != 0 {
		t.Fatalf("recent while the whole library is new: %+v", home.Recent)
	}
	// An older work beside it: now the new one stands out.
	if _, err := f.db.Exec(`INSERT INTO works (id, title, folder, created_at, updated_at) VALUES (99, '舊作', '舊作', 0, 0);
		INSERT INTO episodes (work_id, number, path, added_at) VALUES (99, 1, '舊作/01.mp4', 0)`); err != nil {
		t.Fatal(err)
	}
	if home, _ = f.svc.Home(ctx, f.user, false); len(home.Recent) != 1 || home.Recent[0].Work.ID != workID ||
		home.Recent[0].NewEpisodes != 2 {
		t.Fatalf("recent: %+v", home.Recent)
	}
	// Every work getting episodes, as when all of them are airing, still
	// shows them.
	if _, err := f.db.Exec(`INSERT INTO episodes (work_id, number, path, added_at) VALUES (99, 2, '舊作/02.mp4', ?)`,
		time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if home, _ = f.svc.Home(ctx, f.user, false); len(home.Recent) != 2 {
		t.Fatalf("recent with every work airing: %+v", home.Recent)
	}
	if _, err := f.db.Exec(`DELETE FROM works WHERE id = 99`); err != nil {
		t.Fatal(err)
	}

	w, err := f.svc.Work(ctx, workID, f.user)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Episodes) != 4 || !w.Episodes[0].Available || w.Episodes[2].Available || w.Episodes[0].Format != "mp4" ||
		w.Episodes[0].Title != "第1話" || w.Episodes[0].Summary != "勇者一行人凱旋歸來。" || w.Episodes[1].Summary != "" ||
		w.Next == nil || w.Next.Number != 1 || w.Resume {
		t.Fatalf("work: %+v", w)
	}
	// Bangumi's Chinese in Traditional characters; the Japanese original stays.
	if w.Summary != "旅途開始了。\n\n[簡介原文]\n旅が始まる。" {
		t.Fatalf("summary: %q", w.Summary)
	}
	ep1ID, ep2ID := w.Episodes[0].ID, w.Episodes[1].ID

	path, err := f.svc.EpisodeFile(ctx, ep1ID)
	if err != nil || readFile(t, path) != "episode one" {
		t.Fatalf("episode file: %q %v", path, err)
	}
	if _, err := f.svc.EpisodeFile(ctx, w.Episodes[2].ID); !errors.Is(err, ErrEpisodeNotFound) {
		t.Errorf("episode without file: %v", err)
	}

	// Half-way through episode 1: resume it.
	if err := f.svc.SaveProgress(ctx, f.user, ep1ID, 700, 1440); err != nil {
		t.Fatal(err)
	}
	home, _ = f.svc.Home(ctx, f.user, false)
	if len(home.Continue) != 1 || home.Continue[0].Episode.ID != ep1ID || home.Continue[0].Position != 700 {
		t.Fatalf("continue after half: %+v", home.Continue)
	}
	if sw := home.Shelves[0].Works[0]; !sw.Started || sw.Watched != 0 {
		t.Fatalf("shelf after half: %+v", sw)
	}
	w, _ = f.svc.Work(ctx, workID, f.user)
	if w.Next.ID != ep1ID || !w.Resume {
		t.Fatalf("next after half: %+v resume=%v", w.Next, w.Resume)
	}
	if now, err := f.svc.WatchingNow(ctx); err != nil || len(now) != 1 || now[0].WorkID != workID ||
		now[0].Number != 1 || now[0].Position != 700 {
		t.Fatalf("watching now: %+v %v", now, err)
	}
	if _, err := f.db.Exec(`UPDATE watch_progress SET updated_at = updated_at - 120000`); err != nil {
		t.Fatal(err)
	}
	if now, _ := f.svc.WatchingNow(ctx); len(now) != 0 {
		t.Fatalf("watching two minutes after the last save: %+v", now)
	}

	// Into the credits: finished, so episode 2 is next.
	time.Sleep(2 * time.Millisecond)
	if err := f.svc.SaveProgress(ctx, f.user, ep1ID, 1400, 1440); err != nil {
		t.Fatal(err)
	}
	home, _ = f.svc.Home(ctx, f.user, false)
	if len(home.Continue) != 1 || home.Continue[0].Episode.ID != ep2ID {
		t.Fatalf("continue after finishing: %+v", home.Continue)
	}
	if now, _ := f.svc.WatchingNow(ctx); len(now) != 1 || now[0].Position != 1400 || now[0].UserID != f.user {
		t.Fatalf("watching the credits: %+v", now)
	}
	w, _ = f.svc.Work(ctx, workID, f.user)
	if !w.Episodes[0].Finished || w.Next.ID != ep2ID {
		t.Fatalf("work after finishing: %+v", w)
	}
	// Played again and stopped before the end, it stays watched; only the
	// place to go on from moves.
	time.Sleep(2 * time.Millisecond)
	if err := f.svc.SaveProgress(ctx, f.user, ep1ID, 300, 1440); err != nil {
		t.Fatal(err)
	}
	if w, _ = f.svc.Work(ctx, workID, f.user); !w.Episodes[0].Finished || w.Episodes[0].Position != 300 || w.Next.ID != ep1ID {
		t.Fatalf("work after watching again: %+v", w)
	}
	time.Sleep(2 * time.Millisecond)
	if err := f.svc.SaveProgress(ctx, f.user, ep1ID, 1400, 1440); err != nil {
		t.Fatal(err)
	}

	// Taken out of continue watching, it stays out until watched again.
	if err := f.svc.HideFromContinue(ctx, f.user, workID); err != nil {
		t.Fatal(err)
	}
	if home, _ = f.svc.Home(ctx, f.user, false); len(home.Continue) != 0 {
		t.Fatalf("continue after hiding: %+v", home.Continue)
	}
	if w, _ = f.svc.Work(ctx, workID, f.user); !w.Episodes[0].Finished {
		t.Fatal("hiding lost the progress")
	}
	time.Sleep(2 * time.Millisecond)
	_ = f.svc.SaveProgress(ctx, f.user, ep2ID, 10, 1440)
	if home, _ = f.svc.Home(ctx, f.user, false); len(home.Continue) != 1 || home.Continue[0].Episode.ID != ep2ID {
		t.Fatalf("continue after watching again: %+v", home.Continue)
	}
	if err := f.svc.HideFromContinue(ctx, f.user, 12345); !errors.Is(err, ErrWorkNotFound) {
		t.Errorf("hiding a missing work: %v", err)
	}

	// Finished the last episode with a file: nothing to continue.
	time.Sleep(2 * time.Millisecond)
	_ = f.svc.SaveProgress(ctx, f.user, ep2ID, 1440, 1440)
	home, _ = f.svc.Home(ctx, f.user, false)
	if len(home.Continue) != 0 {
		t.Fatalf("continue after the last episode: %+v", home.Continue)
	}
	if sw := home.Shelves[0].Works[0]; sw.Watched != sw.Available {
		t.Fatalf("shelf after every episode with a file: %+v", sw)
	}
	if h, err := f.svc.History(ctx, f.user, false); err != nil || len(h) != 2 || h[0].Episode.ID != ep2ID ||
		!h[0].Finished || h[0].Work.ID != workID || h[0].Work.Title == "" || h[1].Episode.ID != ep1ID ||
		h[0].At < h[1].At {
		t.Fatalf("history: %+v %v", h, err)
	}
	if h, err := f.svc.History(ctx, f.user+1, false); err != nil || len(h) != 0 {
		t.Fatalf("someone else's history: %+v %v", h, err)
	}

	// Marked by hand: unwatched clears an episode; watched with earlier
	// fills in the ones before, and the one asked for is the latest.
	if err := f.svc.MarkWatched(ctx, f.user, ep1ID, false, false); err != nil {
		t.Fatal(err)
	}
	w, _ = f.svc.Work(ctx, workID, f.user)
	if w.Episodes[0].Finished || w.Episodes[0].Position != 0 || !w.Episodes[1].Finished {
		t.Fatalf("after marking episode 1 unwatched: %+v", w.Episodes)
	}
	if err := f.svc.MarkWatched(ctx, f.user, ep2ID, true, true); err != nil {
		t.Fatal(err)
	}
	w, _ = f.svc.Work(ctx, workID, f.user)
	if !w.Episodes[0].Finished || !w.Episodes[1].Finished || w.Episodes[2].Finished {
		t.Fatalf("after marking through episode 2: %+v", w.Episodes)
	}
	if home, _ = f.svc.Home(ctx, f.user, false); len(home.Continue) != 0 {
		t.Fatalf("continue after marking through the last episode: %+v", home.Continue)
	}
	if h, _ := f.svc.History(ctx, f.user, false); len(h) != 1 || h[0].Episode.ID != ep2ID {
		t.Fatalf("history after marking through episode 2: %+v", h)
	}
	// An episode whose file was taken out is not offered again.
	var ep2Path string
	if err := f.db.QueryRow(`SELECT path FROM episodes WHERE id = ?`, ep2ID).Scan(&ep2Path); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE episodes SET path = NULL WHERE id = ?`, ep2ID); err != nil {
		t.Fatal(err)
	}
	if h, _ := f.svc.History(ctx, f.user, false); len(h) != 0 {
		t.Fatalf("history without the file: %+v", h)
	}
	if _, err := f.db.Exec(`UPDATE episodes SET path = ? WHERE id = ?`, ep2Path, ep2ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.MarkWatched(ctx, f.user, w.Episodes[2].ID, true, false); !errors.Is(err, ErrEpisodeNotFound) {
		t.Errorf("marking an episode without a file: %v", err)
	}

	// The file vanishes (a link whose source was deleted).
	if err := os.Remove(filepath.Join(dir, "葬送的芙莉蓮 - S01E01.mp4")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.EpisodeFile(ctx, ep1ID); !errors.Is(err, library.ErrFileMissing) {
		t.Errorf("missing file: %v", err)
	}

	// A better file for an episode already there is not a new episode.
	if _, err := f.db.Exec(`UPDATE episodes SET added_at = 5 WHERE work_id = ? AND number = 1`, workID); err != nil {
		t.Fatal(err)
	}
	_, again, err := f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeCopy,
		Items: []ImportItem{{Source: ep1, Number: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if j := f.runJobs(t, again); j.Status != jobs.Done {
		t.Fatalf("replacing a file: %+v", j)
	}
	var addedAt int64
	if err := f.db.QueryRow(`SELECT added_at FROM episodes WHERE work_id = ? AND number = 1`, workID).Scan(&addedAt); err != nil || addedAt != 5 {
		t.Errorf("replaced episode added_at = %d, %v; want 5", addedAt, err)
	}
}

func TestStartImportValidates(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	video := filepath.Join(f.src, "a - 01.mp4")
	writeFile(t, video, "x")
	cases := []struct {
		req  ImportRequest
		want error
	}{
		{ImportRequest{SubjectID: 400602, Source: f.src, Mode: "zip", Items: []ImportItem{{Source: video, Number: 1}}}, library.ErrInvalidMode},
		{ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeLink}, library.ErrNothingToImport},
		{ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeLink, Items: []ImportItem{{Source: video, Number: 0}}}, ErrBadEpisodeNumber},
		{ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeLink, Items: []ImportItem{{Source: video, Number: 1}, {Source: video, Number: 1}}}, ErrBadEpisodeNumber},
		{ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeLink, Items: []ImportItem{{Source: filepath.Join(f.root, "x.mp4"), Number: 1}}}, library.ErrOutsideSource},
		{ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeLink, Items: []ImportItem{{Source: filepath.Join(f.src, "..", "x.mp4"), Number: 1}}}, library.ErrOutsideSource},
	}
	for i, c := range cases {
		if _, _, err := f.svc.StartImport(ctx, c.req); !errors.Is(err, c.want) {
			t.Errorf("case %d: got %v, want %v", i, err, c.want)
		}
	}
}

func TestImportReportsFailedFiles(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	good := filepath.Join(f.src, "a - 01.mp4")
	gone := filepath.Join(f.src, "a - 02.mp4")
	writeFile(t, good, "x")
	_, jobID, err := f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeLink,
		Items: []ImportItem{{Source: good, Number: 1}, {Source: gone, Number: 2}}})
	if err != nil {
		t.Fatal(err)
	}
	j := f.runJobs(t, jobID)
	if j.Status != jobs.Failed || !errors.Is(j.Error, ErrEpisodesFailed) || j.Error.Params["episodes"] != "2" {
		t.Fatalf("job: %+v", j)
	}
	var n int
	_ = f.db.QueryRow(`SELECT COUNT(*) FROM episodes WHERE path IS NOT NULL`).Scan(&n)
	if n != 1 {
		t.Errorf("%d episodes have files, want 1", n)
	}
}

func TestSeason(t *testing.T) {
	cases := map[string]string{
		"2023-09-29": "2023-10",
		"2023-10-06": "2023-10",
		"2024-01-05": "2024-01",
		"2023-12-28": "2024-01",
		"2024-05-01": "2024-04",
		"":           "",
	}
	for date, want := range cases {
		if got := season(date); got != want {
			t.Errorf("season(%q) = %q, want %q", date, got, want)
		}
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestImportHere(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	dir := filepath.Join(f.root, "收藏", "Frieren")
	ep1 := filepath.Join(dir, "[Group] Frieren - 01.mkv")
	sub1 := filepath.Join(dir, "[Group] Frieren - 01.tc.ass")
	ep2 := filepath.Join(dir, "S1", "[Group] Frieren - 02.mkv")
	writeFile(t, ep1, "one")
	writeFile(t, sub1, "sub")
	writeFile(t, ep2, "two")

	p, err := f.svc.PreviewHere(ctx, "收藏/Frieren", 400602, "")
	if err != nil {
		t.Fatal(err)
	}
	targets := map[float64]string{}
	for _, file := range p.Files {
		targets[file.Number] = file.Target
	}
	if p.Folder != "收藏/Frieren" || !p.InLibrary || targets[1] != "收藏/Frieren/[Group] Frieren - 01.mkv" ||
		targets[2] != "收藏/Frieren/S1/[Group] Frieren - 02.mkv" {
		t.Fatalf("preview: %+v", p)
	}
	workID, jobID, err := f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Here: "收藏/Frieren",
		Items: []ImportItem{{Source: ep1, Number: 1, Subtitles: []string{sub1}}, {Source: ep2, Number: 2}}})
	if err != nil {
		t.Fatal(err)
	}
	if j := f.runJobs(t, jobID); j.Status != jobs.Done {
		t.Fatalf("job: %+v", j)
	}
	// Nothing moved or was renamed; the work is the folder.
	if readFile(t, ep1) != "one" || readFile(t, ep2) != "two" || readFile(t, sub1) != "sub" {
		t.Fatal("files changed")
	}
	if _, err := os.Stat(filepath.Join(f.root, library.AnimeDir, "葬送的芙莉蓮 (2023)")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a folder made in 動漫: %v", err)
	}
	var folder string
	if err := f.db.QueryRow(`SELECT folder FROM works WHERE id = ?`, workID).Scan(&folder); err != nil || folder != "收藏/Frieren" {
		t.Fatalf("folder = %q, %v", folder, err)
	}
	files, err := f.svc.EpisodeFiles(ctx, workID)
	if err != nil || len(files) != 2 || files[0].Path != "收藏/Frieren/[Group] Frieren - 01.mkv" ||
		files[1].Path != "收藏/Frieren/S1/[Group] Frieren - 02.mkv" {
		t.Fatalf("episodes = %+v, %v", files, err)
	}
	if subs, err := f.svc.subtitlePaths(ctx, files[0].ID); err != nil || len(subs) != 1 || subs[0] != "收藏/Frieren/[Group] Frieren - 01.tc.ass" {
		t.Fatalf("subtitles = %v, %v", subs, err)
	}
	if f.svc.lastMode(ctx) != place.ModeLink {
		t.Error("an import here is no choice of mode")
	}

	// The work lives in one folder: another cannot become it.
	writeFile(t, filepath.Join(f.root, "別處", "Frieren - 03.mkv"), "three")
	if _, err := f.svc.PreviewHere(ctx, "別處", 400602, ""); !errors.Is(err, ErrWorkElsewhere) {
		t.Errorf("preview elsewhere: %v", err)
	}
	if _, _, err := f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Here: "別處",
		Items: []ImportItem{{Source: filepath.Join(f.root, "別處", "Frieren - 03.mkv"), Number: 3}}}); !errors.Is(err, ErrWorkElsewhere) {
		t.Errorf("import elsewhere: %v", err)
	}
	// Nor can a file outside the folder be recorded into it.
	_, jobID, err = f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Here: "收藏/Frieren",
		Items: []ImportItem{{Source: filepath.Join(f.root, "別處", "Frieren - 03.mkv"), Number: 3}}})
	if !errors.Is(err, library.ErrOutsideSource) {
		t.Errorf("a file from outside: %v (job %d)", err, jobID)
	}
}
