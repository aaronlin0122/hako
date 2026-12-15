package anime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/place"
)

func (f *fixture) importOne(t *testing.T, name string) int64 {
	t.Helper()
	ep := filepath.Join(f.src, name)
	writeFile(t, ep, "episode one")
	workID, jobID, err := f.svc.StartImport(context.Background(), ImportRequest{
		SubjectID: 400602, Title: "葬送的芙莉蓮", Source: f.src, Mode: place.ModeCopy,
		Items: []ImportItem{{Source: ep, Number: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if j := f.runJobs(t, jobID); j.Status != jobs.Done {
		t.Fatalf("import: %+v", j)
	}
	return workID
}

func TestManageWorks(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id := f.importOne(t, "Frieren - 01.mp4")

	works, err := f.svc.Works(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(works) != 1 || works[0].ID != id || works[0].Episodes != 1 || works[0].Missing != 0 ||
		works[0].TotalEpisodes != 4 || works[0].SizeBytes != int64(len("episode one")) {
		t.Fatalf("works: %+v", works)
	}
	folder := filepath.Join(f.root, library.AnimeDir, works[0].Folder)

	if err := f.svc.Rename(ctx, id, "  芙莉蓮  "); err != nil {
		t.Fatal(err)
	}
	// The admin's filter folds Chinese scripts and finds the folder too.
	for q, want := range map[string]int{"芙莉莲": 1, "芙莉蓮": 1, filepath.Base(folder): 1, "nothing": 0} {
		if ids, err := f.svc.Matching(ctx, q); err != nil || len(ids) != want || (want == 1 && ids[0] != id) {
			t.Errorf("Matching(%q) = %v, %v", q, ids, err)
		}
	}
	works, _ = f.svc.Works(ctx)
	if works[0].Title != "芙莉蓮" || !works[0].CustomTitle {
		t.Fatalf("renamed: %+v", works[0])
	}
	if err := f.svc.Rename(ctx, 999, "x"); !errors.Is(err, ErrWorkNotFound) {
		t.Fatalf("rename unknown: %v", err)
	}
	// The automatic name is back as soon as the change is answered.
	if err := f.svc.Rename(ctx, id, ""); err != nil {
		t.Fatal(err)
	}
	works, _ = f.svc.Works(ctx)
	if works[0].Title != "葬送的芙莉蓮" || works[0].CustomTitle {
		t.Fatalf("title back from Bangumi: %+v", works[0])
	}

	// A file gone from the library counts as missing.
	ep := filepath.Join(folder, "Season 01", "葬送的芙莉蓮 - S01E01.mp4")
	if err := os.Rename(ep, ep+".bak"); err != nil {
		t.Fatal(err)
	}
	works, _ = f.svc.Works(ctx)
	if works[0].Missing != 1 {
		t.Fatalf("missing: %+v", works[0])
	}

	// Forgetting it keeps the episode and what was watched of it, but not
	// while the library's drive is away: every file would look gone.
	w, err := f.svc.Work(ctx, id, f.user)
	if err != nil {
		t.Fatal(err)
	}
	epID := w.Episodes[0].ID
	if err := f.svc.SaveProgress(ctx, f.user, epID, 300, 1440); err != nil {
		t.Fatal(err)
	}
	anime := filepath.Join(f.root, library.AnimeDir)
	if err := os.Rename(anime, anime+".away"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ForgetMissing(ctx, id); !errors.Is(err, ErrLibraryUnreachable) {
		t.Fatalf("drive away: %v", err)
	}
	if err := os.Rename(anime+".away", anime); err != nil {
		t.Fatal(err)
	}
	if n, err := f.svc.ForgetMissing(ctx, id); err != nil || n != 1 {
		t.Fatalf("forget: %d %v", n, err)
	}
	works, _ = f.svc.Works(ctx)
	if works[0].Missing != 0 || works[0].Episodes != 0 {
		t.Fatalf("after forgetting: %+v", works[0])
	}
	var position float64
	if err := f.db.QueryRow(`SELECT position_seconds FROM watch_progress WHERE episode_id = ?`, epID).
		Scan(&position); err != nil || position != 300 {
		t.Fatalf("progress: %v %v", position, err)
	}
	if n, err := f.svc.ForgetMissing(ctx, id); err != nil || n != 0 {
		t.Fatalf("forget again: %d %v", n, err)
	}
	if _, err := f.svc.ForgetMissing(ctx, 999); !errors.Is(err, ErrWorkNotFound) {
		t.Fatalf("forget unknown: %v", err)
	}
	_ = os.Rename(ep+".bak", ep)

	// Removed but kept: the folder stays to be sorted again.
	if err := f.svc.RemoveWork(ctx, id, false); err != nil {
		t.Fatal(err)
	}
	if works, _ = f.svc.Works(ctx); len(works) != 0 {
		t.Fatalf("still listed: %+v", works)
	}
	if _, err := os.Stat(ep); err != nil {
		t.Fatalf("kept file: %v", err)
	}
	if err := f.svc.RemoveWork(ctx, id, false); !errors.Is(err, ErrWorkNotFound) {
		t.Fatalf("remove twice: %v", err)
	}

	// Removed with its files: the folder goes, the source stays.
	if err := os.RemoveAll(folder); err != nil {
		t.Fatal(err)
	}
	id = f.importOne(t, "Frieren - 01 again.mp4")
	if err := f.svc.RemoveWork(ctx, id, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatalf("folder not deleted: %v", err)
	}
	if readFile(t, filepath.Join(f.src, "Frieren - 01 again.mp4")) != "episode one" {
		t.Fatal("the source was touched")
	}

	// What was put in the folder by hand and never imported is not the
	// work's: it stays, and only the work's files go.
	id = f.importOne(t, "Frieren - 01 again.mp4")
	extra := filepath.Join(folder, "SP", "NCOP.mkv")
	writeFile(t, extra, "extra")
	if err := f.svc.RemoveWork(ctx, id, true); err != nil {
		t.Fatal(err)
	}
	if readFile(t, extra) != "extra" {
		t.Fatal("a file the work did not have was deleted")
	}
	if entries, err := os.ReadDir(folder); err != nil || len(entries) != 1 || entries[0].Name() != "SP" {
		t.Fatalf("left in the folder: %v %v", entries, err)
	}
}

func TestRemoveWorkWaitsForImport(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	ep := filepath.Join(f.src, "a - 01.mp4")
	writeFile(t, ep, "x")
	// The runner is not running, so the import stays queued.
	id, _, err := f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeCopy,
		Items: []ImportItem{{Source: ep, Number: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RemoveWork(ctx, id, true); !errors.Is(err, jobs.ErrImporting) {
		t.Fatalf("remove during import: %v", err)
	}
}

// A folder that cannot move keeps the work whole; once it goes, its share
// links and failed imports go with it, so a later work given the same id
// inherits neither.
func TestRemoveWorkMovesFirst(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	writeFile(t, filepath.Join(f.src, "Frieren - 01.mp4"), "episode one")
	id := f.importOne(t, "Frieren - 01.mp4")
	if _, err := f.db.Exec(`INSERT INTO share_links (token_hash, target_kind, target_id, created_by, created_at)
		VALUES (x'01', 'anime', ?, ?, 0)`, id, f.user); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO jobs (kind, subject, payload, status, created_at)
		VALUES ('anime.import', 't', json_object('workId', ?), 'failed', 0)`, id); err != nil {
		t.Fatal(err)
	}
	// A file where the trash folder should be makes the move fail.
	block := filepath.Join(f.root, filepath.FromSlash(library.TrashDir))
	writeFile(t, block, "in the way")
	if err := f.svc.RemoveWork(ctx, id, true); err == nil {
		t.Fatal("removed though the folder could not move")
	}
	count := func(q string) (n int) {
		t.Helper()
		if err := f.db.QueryRow(q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count(`SELECT COUNT(*) FROM works`) != 1 || count(`SELECT COUNT(*) FROM share_links`) != 1 {
		t.Fatal("a failed move took the work or its link")
	}
	if err := os.Remove(block); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RemoveWork(ctx, id, true); err != nil {
		t.Fatal(err)
	}
	if n := count(`SELECT COUNT(*) FROM share_links`) + count(`SELECT COUNT(*) FROM jobs WHERE kind = 'anime.import'`); n != 0 {
		t.Fatalf("%d links or imports left behind", n)
	}
}

// A refresh that ends after the work was removed does not bring it back.
func TestRefreshAfterRemove(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	writeFile(t, filepath.Join(f.src, "Frieren - 01.mp4"), "episode one")
	id := f.importOne(t, "Frieren - 01.mp4")
	if err := f.svc.RemoveWork(ctx, id, false); err != nil {
		t.Fatal(err)
	}
	subj, _ := f.svc.bgm.Subject(ctx, 400602)
	if _, err := f.svc.saveWork(ctx, id, subj, nil, metadata{title: "x"}, "x", false, ""); !errors.Is(err, ErrWorkNotFound) {
		t.Fatalf("saved a removed work: %v", err)
	}
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM works`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("works: %d %v", n, err)
	}
}

// A work imported again after one was removed with its files kept gets a
// folder of its own, not the old one with the leftovers.
func TestNewWorkAvoidsLeftFolder(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	writeFile(t, filepath.Join(f.src, "Frieren - 01.mp4"), "episode one")
	id := f.importOne(t, "Frieren - 01.mp4")
	before, err := f.svc.workByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RemoveWork(ctx, id, false); err != nil {
		t.Fatal(err)
	}
	id = f.importOne(t, "Frieren - 01.mp4")
	after, err := f.svc.workByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if after.folder == before.folder {
		t.Fatalf("new work took the old folder %q", after.folder)
	}
}

// A move cut short after the file went and before it was recorded is
// recorded on the next run, not failed for its missing source.
func TestMoveCutShortIsRecorded(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	ep := filepath.Join(f.src, "Frieren - 01.mp4")
	writeFile(t, ep, "episode one")
	id, _, err := f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeMove,
		Items: []ImportItem{{Source: ep, Number: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	w, err := f.svc.workByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	root, err := f.svc.animeRoot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rel := targetPath(w.folder, w.title, 1, ep)
	dst := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(ep, dst); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.importOne(ctx, root, w, place.ModeMove, ImportItem{Source: ep, Number: 1}, nil); err != nil {
		t.Fatal(err)
	}
	var path string
	if err := f.db.QueryRow(`SELECT path FROM episodes WHERE work_id = ? AND number = 1`, id).Scan(&path); err != nil || path != rel {
		t.Fatalf("episode path %q %v", path, err)
	}
}

// A better file for an episode puts the one it replaces in the trash, not
// beside it unlisted.
func TestReplacedFileGoesToTrash(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id := f.importOne(t, "Frieren - 01.mp4")
	w, err := f.svc.workByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	root, err := f.svc.animeRoot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(root, filepath.FromSlash(targetPath(w.folder, w.title, 1, "x.mp4")))
	if _, err := os.Stat(first); err != nil {
		t.Fatal(err)
	}
	better := filepath.Join(f.src, "Frieren - 01 BD.mkv")
	writeFile(t, better, "episode one, better")
	if err := f.svc.importOne(ctx, root, w, place.ModeCopy, ImportItem{Source: better, Number: 1}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatalf("replaced file still in the folder: %v", err)
	}
	trash, _ := filepath.Glob(filepath.Join(f.root, filepath.FromSlash(library.TrashDir), "*-anime-episode-*"))
	if len(trash) != 1 {
		t.Fatalf("trash: %v", trash)
	}
}

// A better file of the same type takes the old one's name; the old one goes
// to the trash.
func TestReplacedSameType(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id := f.importOne(t, "Frieren - 01.mp4")
	w, err := f.svc.workByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	root, err := f.svc.animeRoot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	better := filepath.Join(f.src, "Frieren - 01 BD.mp4")
	writeFile(t, better, "episode one, better")
	if err := f.svc.importOne(ctx, root, w, place.ModeMove, ImportItem{Source: better, Number: 1}, nil); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(root, filepath.FromSlash(targetPath(w.folder, w.title, 1, "x.mp4")))
	if b, err := os.ReadFile(first); err != nil || string(b) != "episode one, better" {
		t.Fatalf("episode file = %q, %v", b, err)
	}
	trash, _ := filepath.Glob(filepath.Join(f.root, filepath.FromSlash(library.TrashDir), "*-anime-work-*"))
	if len(trash) != 1 {
		t.Fatalf("trash: %v", trash)
	}
}

// A better file that cannot be put in leaves the old one where it was.
func TestReplacedSameTypeFails(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id := f.importOne(t, "Frieren - 01.mp4")
	w, err := f.svc.workByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	root, err := f.svc.animeRoot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	better := filepath.Join(f.src, "Frieren - 01 BD.mp4")
	writeFile(t, better, "episode one, better")
	// The copy stops once it has begun, the old file already put away.
	stopped, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := func(int64) { cancel() }
	if err := f.svc.importOne(stopped, root, w, place.ModeCopy, ImportItem{Source: better, Number: 1}, stop); !errors.Is(err, context.Canceled) {
		t.Fatalf("copy that was stopped: %v", err)
	}
	first := filepath.Join(root, filepath.FromSlash(targetPath(w.folder, w.title, 1, "x.mp4")))
	if b, err := os.ReadFile(first); err != nil || string(b) == "episode one, better" {
		t.Fatalf("episode file = %q, %v", b, err)
	}
}

// One episode's file goes to the trash; the episode stays, without a file,
// and so does its watch progress.
func TestRemoveEpisodeFile(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	video, subtitle := filepath.Join(f.src, "Frieren - 01.mp4"), filepath.Join(f.src, "Frieren - 01.tc.ass")
	writeFile(t, video, "episode one")
	writeFile(t, subtitle, "sub-tc")
	id, jobID, err := f.svc.StartImport(ctx, ImportRequest{
		SubjectID: 400602, Title: "葬送的芙莉蓮", Source: f.src, Mode: place.ModeCopy,
		Items: []ImportItem{{Source: video, Number: 1, Subtitles: []string{subtitle}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if j := f.runJobs(t, jobID); j.Status != jobs.Done {
		t.Fatalf("import: %+v", j)
	}
	subs, err := f.svc.subtitlePaths(ctx, 1)
	if err != nil || len(subs) != 1 {
		t.Fatalf("subtitles imported = %v, %v", subs, err)
	}
	sub := filepath.Join(f.root, library.AnimeDir, filepath.FromSlash(subs[0]))
	eps, err := f.svc.EpisodeFiles(ctx, id)
	if err != nil || len(eps) != 1 || eps[0].Number != 1 || eps[0].Size != int64(len("episode one")) {
		t.Fatalf("episode files = %+v, %v", eps, err)
	}
	ep := eps[0]
	file := filepath.Join(f.root, library.AnimeDir, filepath.FromSlash(ep.Path))
	if _, err := f.db.Exec(`INSERT INTO watch_progress (user_id, episode_id, position_seconds, duration_seconds, updated_at)
		VALUES (?, ?, 60, 1400, 0)`, f.user, ep.ID); err != nil {
		t.Fatal(err)
	}

	// A file where the trash folder should be makes the move fail: the
	// episode keeps its file.
	block := filepath.Join(f.root, filepath.FromSlash(library.TrashDir))
	writeFile(t, block, "in the way")
	if err := f.svc.RemoveEpisodeFile(ctx, ep.ID); err == nil {
		t.Fatal("removed though the file could not move")
	}
	if eps, _ := f.svc.EpisodeFiles(ctx, id); len(eps) != 1 {
		t.Fatal("a failed move took the episode's file")
	}
	os.Remove(block)

	if err := f.svc.RemoveEpisodeFile(ctx, ep.ID); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{file, sub} {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s still in the library: %v", filepath.Base(p), err)
		}
		trashed, _ := filepath.Glob(filepath.Join(block, "*-anime-episode-*"+filepath.Base(p)))
		if len(trashed) != 1 {
			t.Fatalf("%s not in the trash: %v", filepath.Base(p), trashed)
		}
	}
	if eps, _ := f.svc.EpisodeFiles(ctx, id); len(eps) != 0 {
		t.Fatalf("episode still has a file: %+v", eps)
	}
	var episodes, progress int
	f.db.QueryRow(`SELECT COUNT(*) FROM episodes WHERE work_id = ?`, id).Scan(&episodes)
	f.db.QueryRow(`SELECT COUNT(*) FROM watch_progress WHERE episode_id = ?`, ep.ID).Scan(&progress)
	if episodes == 0 || progress != 1 {
		t.Fatalf("%d episodes, %d progress rows left", episodes, progress)
	}
	if err := f.svc.RemoveEpisodeFile(ctx, ep.ID); !errors.Is(err, ErrEpisodeNotFound) {
		t.Fatalf("again: %v", err)
	}
	if _, err := f.svc.EpisodeFiles(ctx, 999); !errors.Is(err, ErrWorkNotFound) {
		t.Fatalf("no such work: %v", err)
	}
}
