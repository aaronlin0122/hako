package anime

import (
	"context"
	"path/filepath"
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

	// Without a key, Bangumi's text as it is.
	p, err := f.svc.Preview(ctx, f.src, 400602, "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "葬送的芙莉莲" || p.Metadata != FromBangumiNoKey {
		t.Fatalf("no key: %q %q", p.Title, p.Metadata)
	}

	if err := f.tmdb.SetKey(ctx, tmdbKey); err != nil {
		t.Fatal(err)
	}
	if p, err = f.svc.Preview(ctx, f.src, 400602, ""); err != nil {
		t.Fatal(err)
	}
	if p.Title != "葬送的芙莉蓮" || p.Metadata != FromTMDB || p.Folder != "葬送的芙莉蓮 (2023)" {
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
