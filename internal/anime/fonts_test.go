package anime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/media"
	"github.com/aaronlin0122/hako/internal/place"
)

// TestFontsAreStoredOnce checks that a font two episodes both carry is
// stored, and named, once, and that the episodes' own caches keep no copy.
func TestFontsAreStoredOnce(t *testing.T) {
	tools, err := media.FindTools(t.Context())
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	f := newFixture(t)
	f.svc.UseTools(tools, nil)
	ctx := context.Background()
	if err := os.MkdirAll(f.src, 0o755); err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(t.TempDir(), "Shared.TTF")
	own := filepath.Join(t.TempDir(), "own.otf")
	writeFile(t, shared, "the font both carry")
	writeFile(t, own, "the second episode's own font")
	var items []ImportItem
	for n, fonts := range [][]string{{shared}, {shared, own}} {
		video := filepath.Join(f.src, fmt.Sprintf("a - %02d.mkv", n+1))
		args := []string{"-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=160x90:duration=2",
			"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p"}
		for _, font := range fonts {
			args = append(args, "-attach", font)
		}
		args = append(args, "-metadata:s:t", "mimetype=font/ttf", video)
		if out, err := exec.Command(tools.FFmpeg, args...).CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg: %v %s", err, out)
		}
		items = append(items, ImportItem{Source: video, Number: float64(n + 1)})
	}
	_, jobID, err := f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeLink, Items: items})
	if err != nil {
		t.Fatal(err)
	}
	if j := f.runJobs(t, jobID); j.Status != jobs.Done {
		t.Fatalf("import: %+v", j)
	}
	rows, err := f.db.Query(`SELECT id FROM episodes WHERE path IS NOT NULL ORDER BY number`)
	if err != nil {
		t.Fatal(err)
	}
	var episodes []int64
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		episodes = append(episodes, id)
	}
	rows.Close()

	var fonts [][]string
	for _, id := range episodes {
		p, err := f.svc.Playback(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		fonts = append(fonts, p.Fonts)
		if _, err := os.Stat(filepath.Join(f.svc.cacheDir(id), "fonts")); !os.IsNotExist(err) {
			t.Errorf("episode %d keeps its own fonts: %v", id, err)
		}
	}
	if len(fonts) != 2 || len(fonts[0]) != 1 || len(fonts[1]) != 2 || fonts[1][0] != fonts[0][0] {
		t.Fatalf("fonts = %q", fonts)
	}
	if filepath.Ext(fonts[0][0]) != ".ttf" || filepath.Ext(fonts[1][1]) != ".otf" {
		t.Errorf("extensions: %q", fonts)
	}
	path, err := f.svc.FontFile(fonts[1][1])
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "the second episode's own font" {
		t.Errorf("stored font = %q", b)
	}
	stored, _ := os.ReadDir(filepath.Join(f.svc.mediaDir, fontsDir))
	if len(stored) != 2 {
		t.Errorf("%d fonts stored, want 2", len(stored))
	}
	// A cleared shared folder is filled again on the next play.
	if err := os.RemoveAll(filepath.Join(f.svc.mediaDir, fontsDir)); err != nil {
		t.Fatal(err)
	}
	if p, err := f.svc.Playback(ctx, episodes[1]); err != nil || len(p.Fonts) != 2 {
		t.Fatalf("after clearing: %v %v", p, err)
	}
	if _, err := f.svc.FontFile(fonts[1][1]); err != nil {
		t.Errorf("not stored again: %v", err)
	}
	for _, name := range []string{"../fonts.json", "Shared.TTF", strings.Repeat("0", 64)} {
		if _, err := f.svc.FontFile(name); !errors.Is(err, ErrNoSuchTrack) {
			t.Errorf("FontFile(%q) = %v", name, err)
		}
	}
}

// TestPruneFonts checks that only fonts no episode lists, stored over a day
// ago, are removed.
func TestPruneFonts(t *testing.T) {
	f := newFixture(t)
	if err := f.svc.PruneFonts(time.Now()); err != nil {
		t.Fatalf("no store yet: %v", err)
	}
	store := filepath.Join(f.svc.mediaDir, fontsDir)
	name := func(c string) string { return strings.Repeat(c, 64) + ".ttf" }
	listed, orphan, fresh := name("a"), name("b"), name("c")
	for _, n := range []string{listed, orphan, fresh, "notes.txt"} {
		writeFile(t, filepath.Join(store, n), n)
	}
	old := time.Now().Add(-48 * time.Hour)
	for _, n := range []string{listed, orphan, "notes.txt"} {
		if err := os.Chtimes(filepath.Join(store, n), old, old); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(f.svc.cacheDir(7), fontIndex), `["`+listed+`"]`)
	writeFile(t, filepath.Join(f.svc.cacheDir(8), fontIndex), `not json`)
	if err := f.svc.PruneFonts(time.Now()); err != nil {
		t.Fatal(err)
	}
	for n, want := range map[string]bool{listed: true, orphan: false, fresh: true, "notes.txt": true} {
		_, err := os.Stat(filepath.Join(store, n))
		if (err == nil) != want {
			t.Errorf("%s kept = %v, want %v", n, err == nil, want)
		}
	}
}

func TestPruneCaches(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if err := f.svc.PruneCaches(ctx); err != nil {
		t.Fatalf("no caches yet: %v", err)
	}
	if _, err := f.db.Exec(`INSERT INTO works (id, title, folder, created_at, updated_at) VALUES (1, 'W', 'W', 0, 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO episodes (id, work_id, number, path) VALUES (5, 1, 1, 'W/1.mkv'), (6, 1, 2, NULL)`); err != nil {
		t.Fatal(err)
	}
	// 5 is in the library; 6 was forgotten and 9 removed, with an analysis
	// writing their caches again afterwards.
	for _, id := range []int64{5, 6, 9} {
		writeFile(t, filepath.Join(f.svc.cacheDir(id), "thumbnail.jpg"), "jpg")
	}
	writeFile(t, filepath.Join(f.svc.mediaDir, fontsDir, "a.ttf"), "font")
	if err := f.svc.PruneCaches(ctx); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int64]bool{5: true, 6: false, 9: false} {
		if _, err := os.Stat(f.svc.cacheDir(id)); (err == nil) != want {
			t.Errorf("cache of %d kept: %v, want %v", id, err == nil, want)
		}
	}
	if _, err := os.Stat(filepath.Join(f.svc.mediaDir, fontsDir, "a.ttf")); err != nil {
		t.Errorf("font store touched: %v", err)
	}
}
