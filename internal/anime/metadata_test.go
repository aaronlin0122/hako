package anime

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronlin0122/hako/internal/place"
)

type workText struct {
	title, summary string
	tmdbID         int64
	custom         bool
	episodes       map[float64]string
}

func (f *fixture) workText(t *testing.T, id int64) workText {
	t.Helper()
	var w workText
	if err := f.db.QueryRow(`SELECT title, summary, tmdb_id, custom_title FROM works WHERE id = ?`, id).
		Scan(&w.title, &w.summary, &w.tmdbID, &w.custom); err != nil {
		t.Fatal(err)
	}
	rows, err := f.db.Query(`SELECT number, title FROM episodes WHERE work_id = ?`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	w.episodes = map[float64]string{}
	for rows.Next() {
		var n float64
		var title string
		if err := rows.Scan(&n, &title); err != nil {
			t.Fatal(err)
		}
		w.episodes[n] = title
	}
	return w
}

func TestTextFromTMDB(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	ep1 := filepath.Join(f.src, "Frieren - 01.mp4")
	writeFile(t, ep1, "episode one")

	// Without a key, Bangumi's text in Traditional characters.
	p, err := f.svc.Preview(ctx, f.src, 400602, "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "葬送的芙莉蓮" || p.Metadata != FromBangumiNoKey {
		t.Fatalf("no key: %q %q", p.Title, p.Metadata)
	}

	if err := f.tmdb.SetKey(ctx, tmdbKey); err != nil {
		t.Fatal(err)
	}
	if p, err = f.svc.Preview(ctx, f.src, 400602, ""); err != nil {
		t.Fatal(err)
	}
	if p.Title != "葬送的芙莉蓮" || p.Metadata != FromTMDB || p.Folder != "動漫/葬送的芙莉蓮 (2023)" {
		t.Fatalf("with a key: %+v", p)
	}

	workID, _, err := f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeCopy,
		Items: []ImportItem{{Source: ep1, Number: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	w := f.workText(t, workID)
	if w.title != "葬送的芙莉蓮" || w.summary != "勇者一行人打倒魔王之後。" || w.tmdbID != 1 || w.custom {
		t.Errorf("work: %+v", w)
	}
	// TMDB names episode 1; the others keep Bangumi's titles.
	if w.episodes[1] != "冒險的結束" || w.episodes[2] != "第2話" {
		t.Errorf("episodes: %v", w.episodes)
	}

	// A title the admin types stays through refreshes.
	if _, _, err := f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Title: "芙莉蓮", Source: f.src,
		Mode: place.ModeCopy, Items: []ImportItem{{Source: ep1, Number: 1}}}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.refreshWork(ctx, workID); err != nil {
		t.Fatal(err)
	}
	if w := f.workText(t, workID); w.title != "芙莉蓮" || !w.custom || w.summary != "勇者一行人打倒魔王之後。" {
		t.Errorf("after refresh: %+v", w)
	}
	// More episodes keep it, as the preview offers it.
	if p, err := f.svc.Preview(ctx, f.src, 400602, ""); err != nil || p.Title != "芙莉蓮" {
		t.Fatalf("preview of more episodes: %+v %v", p, err)
	}
	if _, _, err := f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Title: "芙莉蓮", Source: f.src,
		Mode: place.ModeCopy, Items: []ImportItem{{Source: ep1, Number: 1}}}); err != nil {
		t.Fatal(err)
	}
	if w := f.workText(t, workID); w.title != "芙莉蓮" || !w.custom {
		t.Errorf("after more episodes: %+v", w)
	}

	// TMDB not answering changes nothing, and the work stays due.
	base := f.tmdb.BaseURL
	f.tmdb.BaseURL = "http://127.0.0.1:1"
	if err := f.svc.refreshWork(ctx, workID); err == nil {
		t.Error("refreshed without TMDB")
	}
	if w := f.workText(t, workID); w.title != "芙莉蓮" || w.tmdbID != 1 || w.summary != "勇者一行人打倒魔王之後。" {
		t.Errorf("after TMDB failed: %+v", w)
	}
	f.tmdb.BaseURL = base

	// A work imported before TMDB was set up gets its text on refresh.
	if _, err := f.db.Exec(`UPDATE works SET title = '葬送的芙莉莲', summary = '旅途', tmdb_id = 0, custom_title = 0`); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RefreshSoon(ctx); err != nil {
		t.Fatal(err)
	}
	f.svc.refreshDue(ctx)
	if w := f.workText(t, workID); w.title != "葬送的芙莉蓮" || w.tmdbID != 1 || w.summary != "勇者一行人打倒魔王之後。" {
		t.Errorf("refreshed: %+v", w)
	}
}

func TestImagesFromTMDB(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	ep1 := filepath.Join(f.src, "Frieren - 01.mp4")
	writeFile(t, ep1, "episode one")
	if err := f.tmdb.SetKey(ctx, tmdbKey); err != nil {
		t.Fatal(err)
	}
	id, _, err := f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeCopy,
		Items: []ImportItem{{Source: ep1, Number: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	// The Japanese poster, though the English one is rated higher.
	if poster, backdrop := f.imageFiles(t, id); poster != "tmdb poster-ja.jpg" || backdrop != "tmdb backdrop.jpg" {
		t.Fatalf("images: %q %q", poster, backdrop)
	}
	w, err := f.svc.Work(ctx, id, f.user)
	if err != nil || !w.HasPoster || !w.HasBackdrop || w.ImagesAt == 0 {
		t.Fatalf("work: %+v %v", w, err)
	}

	if err := f.svc.ChooseImages(ctx, id, "/elsewhere.jpg", ""); !errors.Is(err, ErrImageNotOffered) {
		t.Errorf("unoffered poster: %v", err)
	}
	if err := f.svc.ChooseImages(ctx, id, "/poster-en.jpg", ""); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.refreshWork(ctx, id); err != nil {
		t.Fatal(err)
	}
	if poster, backdrop := f.imageFiles(t, id); poster != "tmdb poster-en.jpg" || backdrop != "" {
		t.Errorf("chosen, after a refresh: %q %q", poster, backdrop)
	}

	// Back to hako's picks.
	if err := f.svc.DefaultImages(ctx, id); err != nil {
		t.Fatal(err)
	}
	if poster, _ := f.imageFiles(t, id); poster != "tmdb poster-ja.jpg" {
		t.Errorf("default: %q", poster)
	}
	imgs, err := f.svc.Images(ctx, id)
	if err != nil || imgs.Custom || imgs.Poster != "/poster-ja.jpg" || len(imgs.Posters) != 2 ||
		!strings.HasSuffix(imgs.BangumiPoster, "/poster.jpg") {
		t.Errorf("images: %+v %v", imgs, err)
	}
}
