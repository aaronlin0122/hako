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
	files := lib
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
	// Nor with a new, empty disk in its place.
	for _, name := range []string{"軟體", "音樂"} {
		os.MkdirAll(filepath.Join(lib, name), 0o755)
	}
	if err := f.svc.Mirror(ctx); !errors.Is(err, ErrLibraryEmpty) {
		t.Fatalf("mirror of an empty library: %v", err)
	}
	if read("軟體/7-Zip/7z.exe") != "seven" || read("音樂/OST/01.flac") != "one" {
		t.Fatal("the mirror changed for an empty library")
	}
	os.RemoveAll(lib)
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
	// The copy a changed file replaced is set aside too.
	replaced := filepath.Join(dir, removedDir, f.now.Format(dayLayout), "音樂", "OST", "01.flac")
	if b, _ := os.ReadFile(replaced); string(b) != "one" {
		t.Fatalf("the replaced copy was not set aside: %q", b)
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

	// A category left with no file keeps its copies.
	os.RemoveAll(filepath.Join(files, "音樂", "OST"))
	if err := f.svc.Mirror(ctx); err != nil {
		t.Fatal(err)
	}
	if read("音樂/OST/01.flac") != "one, remastered" {
		t.Fatal("an emptied category's copies were set aside")
	}

	if err := f.svc.SetMirror(ctx, false); err != nil {
		t.Fatal(err)
	}
	if f.svc.Status(ctx).Resources.On {
		t.Fatal("still on after turning off")
	}
}

// Files still being written are not mirrored; one file that will not copy
// does not stop the rest; a stopped hako stops the copying; a resources
// folder that is gone while the mirror holds files sets nothing aside.
func TestMirrorEdges(t *testing.T) {
	src, dst, aside := t.TempDir(), t.TempDir(), t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(src, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a/1.bin", "1")
	write("a/2.bin.hako-part", "half")
	write("b/3.bin", "3")
	write("c/4.bin", "4")
	// b/3.bin cannot be written: a folder stands where it would go.
	if err := os.MkdirAll(filepath.Join(dst, "b", "3.bin", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	copied, _, _, err := mirror(context.Background(), src, dst, aside)
	if !errors.Is(err, ErrMirrorFailed) || copied != 2 {
		t.Fatalf("copied %d, err %v", copied, err)
	}
	if !exists(filepath.Join(dst, "c", "4.bin")) || exists(filepath.Join(dst, "a", "2.bin.hako-part")) {
		t.Fatal("the files after the failed one, or an unfinished one, went wrong")
	}

	write("d/5.bin", "5")
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, _, err := mirror(stopped, src, dst, aside); !errors.Is(err, context.Canceled) || exists(filepath.Join(dst, "d", "5.bin")) {
		t.Fatalf("stopped mirror: %v", err)
	}

	if _, _, _, err := mirror(context.Background(), filepath.Join(src, "gone"), dst, aside); !errors.Is(err, ErrLibraryMissing) {
		t.Fatalf("resources folder gone: %v", err)
	}
	if !exists(filepath.Join(dst, "a", "1.bin")) {
		t.Fatal("files set aside while the resources folder was gone")
	}

	// A link to a file is kept as the file; one to nothing is passed over.
	outside := filepath.Join(t.TempDir(), "real.bin")
	os.WriteFile(outside, []byte("real"), 0o644)
	if os.Symlink(outside, filepath.Join(src, "e.bin")) != nil || os.Symlink(outside+"-gone", filepath.Join(src, "f.bin")) != nil {
		t.Skip("no symbolic links here")
	}
	os.RemoveAll(filepath.Join(dst, "b"))
	if _, _, _, err := mirror(context.Background(), src, dst, aside); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dst, "e.bin")); string(got) != "real" || exists(filepath.Join(dst, "f.bin")) {
		t.Fatalf("linked file mirrored as %q", got)
	}
}

// A library moved around the backup folder after it was chosen is not
// mirrored into itself.
func TestMirrorIntoItself(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	lib := t.TempDir()
	inside := filepath.Join(lib, "軟體", "備份")
	if _, err := f.svc.SetDir(ctx, inside); err != nil {
		t.Fatal(err)
	}
	f.svc.opts.Library = func(context.Context) string { return lib }
	if err := f.svc.Mirror(ctx); !errors.Is(err, ErrDirInFiles) {
		t.Fatalf("mirror into the resources: %v", err)
	}
	if exists(filepath.Join(inside, ResourcesDir)) {
		t.Fatal("resources copied into themselves")
	}
}

// A mirror asked for in the background is done by Run.
func TestMirrorLater(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	f := newFixture(t)
	lib := t.TempDir()
	f.svc.opts.Library = func(context.Context) string { return lib }
	if err := os.MkdirAll(filepath.Join(lib, "電子書"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lib, "電子書", "1.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := f.svc.SetDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	ran := make(chan struct{})
	go func() { f.svc.Run(ctx); close(ran) }()

	if err := f.svc.SetMirror(ctx, true); err != nil {
		t.Fatal(err)
	}
	// One file is mirrored at once, maybe before Status is asked: whether
	// it ran shows in what it left.
	for deadline := time.Now().Add(10 * time.Second); f.svc.Status(ctx).Resources.Running; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("mirror still running after 10 s")
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, ResourcesDir, "電子書", "1.txt")); string(b) != "one" {
		t.Fatal("not mirrored")
	}
	stop()
	<-ran
}

func TestMirrorKeepsEveryVersionSetAside(t *testing.T) {
	ctx := context.Background()
	src, dst, aside := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "day")
	p := filepath.Join(src, "a.bin")
	if err := os.WriteFile(p, []byte("good"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Another file, so the folder is not left empty, which keeps its copies.
	if err := os.WriteFile(filepath.Join(src, "b.bin"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := mirror(ctx, src, dst, aside); err != nil {
		t.Fatal(err)
	}
	// Overwritten by mistake, then deleted, the same day.
	if err := os.WriteFile(p, []byte("bad, longer"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := mirror(ctx, src, dst, aside); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := mirror(ctx, src, dst, aside); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(aside, "a.bin")); err != nil || string(b) != "good" {
		t.Errorf("first version: %q %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(aside, "a (2).bin")); err != nil || string(b) != "bad, longer" {
		t.Errorf("second version: %q %v", b, err)
	}
}
