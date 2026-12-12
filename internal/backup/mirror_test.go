package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMirror(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	lib := t.TempDir()
	f.svc.opts.Library = func(context.Context) string { return lib }
	files := filepath.Join(lib, "files")
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(files, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("軟體/7-Zip/7z.exe", "seven")
	write("音樂/OST/01.flac", "one")

	if err := f.svc.SetMirror(ctx, true); !errors.Is(err, ErrNoDir) {
		t.Fatalf("mirror without a folder: %v", err)
	}
	dir := t.TempDir()
	if _, err := f.svc.SetDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := f.conn.Exec(`INSERT INTO settings (key, value) VALUES ('backup_resources', '1')`); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Mirror(ctx); err != nil {
		t.Fatal(err)
	}
	mirrored := filepath.Join(dir, ResourcesDir)
	read := func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(mirrored, filepath.FromSlash(rel)))
		return string(b)
	}
	if read("軟體/7-Zip/7z.exe") != "seven" || read("音樂/OST/01.flac") != "one" {
		t.Fatal("first mirror did not copy everything")
	}
	st := f.svc.Status(ctx).Resources
	if !st.On || st.Running || st.Error != nil || !st.Synced.Equal(f.now.Truncate(time.Second)) {
		t.Fatalf("status = %+v", st)
	}

	// With the library's drive not plugged in, the copies stay.
	away := lib + ".away"
	if err := os.Rename(lib, away); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Mirror(ctx); !errors.Is(err, ErrLibraryMissing) {
		t.Fatalf("mirror without the library: %v", err)
	}
	if read("軟體/7-Zip/7z.exe") != "seven" || f.svc.Status(ctx).Resources.Error != ErrLibraryMissing {
		t.Fatal("the mirror changed without the library")
	}
	if err := os.Rename(away, lib); err != nil {
		t.Fatal(err)
	}

	// A changed file is copied again, a removed one set aside, and an
	// unchanged one left alone.
	unchanged := filepath.Join(mirrored, "軟體", "7-Zip", "7z.exe")
	write("音樂/OST/01.flac", "one, remastered")
	os.Chtimes(filepath.Join(files, "音樂", "OST", "01.flac"), f.now, f.now)
	os.RemoveAll(filepath.Join(files, "軟體"))
	write("軟體/VLC/vlc.exe", "vlc")
	f.now = f.now.Add(24 * time.Hour)
	if err := f.svc.Mirror(ctx); err != nil {
		t.Fatal(err)
	}
	if read("音樂/OST/01.flac") != "one, remastered" || read("軟體/VLC/vlc.exe") != "vlc" {
		t.Fatal("changes were not mirrored")
	}
	if _, err := os.Stat(unchanged); !os.IsNotExist(err) {
		t.Fatalf("a removed file stayed in the mirror: %v", err)
	}
	aside := filepath.Join(dir, removedDir, f.now.Format(dayLayout), "軟體", "7-Zip", "7z.exe")
	if b, _ := os.ReadFile(aside); string(b) != "seven" {
		t.Fatalf("the removed file was not set aside: %q", b)
	}
	if _, err := os.Stat(filepath.Join(mirrored, "軟體", "7-Zip")); !os.IsNotExist(err) {
		t.Fatal("the emptied folder stayed")
	}

	// Set-aside files go after thirty days.
	f.now = f.now.Add(keepRemoved + 24*time.Hour)
	if err := f.svc.Mirror(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(aside); !os.IsNotExist(err) {
		t.Fatalf("old set-aside files were kept: %v", err)
	}
	if read("音樂/OST/01.flac") != "one, remastered" {
		t.Fatal("pruning touched the mirror")
	}

	if err := f.svc.SetMirror(ctx, false); err != nil {
		t.Fatal(err)
	}
	if f.svc.Status(ctx).Resources.On {
		t.Fatal("still on after turning off")
	}
}
