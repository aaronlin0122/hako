package ffmpeg

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// buildServer publishes one build whose ffmpeg prints version, like BtbN's
// release: the zip and checksums.sha256.
type buildServer struct {
	mu        sync.Mutex
	zip       []byte
	checksum  string
	downloads int
}

func (b *buildServer) publish(t *testing.T, version string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	dir := "ffmpeg-n" + Series + "-latest-win64-gpl-" + Series + "/bin/"
	for name, script := range map[string]string{
		"ffmpeg":  "#!/bin/sh\necho 'ffmpeg version " + version + " Copyright (c) the FFmpeg developers'\n",
		"ffprobe": "#!/bin/sh\necho ffprobe\n",
	} {
		w, err := zw.Create(dir + Program(name))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(script))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	b.mu.Lock()
	b.zip, b.checksum = buf.Bytes(), hex.EncodeToString(sum[:])
	b.mu.Unlock()
}

func (b *buildServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch r.URL.Path {
	case "/checksums.sha256":
		_, _ = w.Write([]byte("0000  ffmpeg-master-latest-win64-gpl.zip\n" + b.checksum + "  " + Asset + "\n"))
	case "/" + Asset:
		b.downloads++
		_, _ = w.Write(b.zip)
	default:
		http.NotFound(w, r)
	}
}

func newManager(t *testing.T, url string, installed func()) (*Manager, string) {
	t.Helper()
	dir, data := t.TempDir(), t.TempDir()
	return New(Options{Dir: dir, StateFile: filepath.Join(data, "ffmpeg.json"), WorkDir: filepath.Join(data, "work"),
		BaseURL: url + "/", Installed: installed}), dir
}

func waitFor(t *testing.T, m *Manager, ok func(Status) bool) Status {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if st := m.Status(); ok(st) {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("status: %+v", m.Status())
	return Status{}
}

func TestInstallsWhenMissingThenOffersUpdates(t *testing.T) {
	builds := &buildServer{}
	builds.publish(t, "n9.1-1-gaaaaaaa")
	srv := httptest.NewServer(builds)
	defer srv.Close()

	var installs int
	var mu sync.Mutex
	m, dir := newManager(t, srv.URL, func() { mu.Lock(); installs++; mu.Unlock() })
	if st := m.Status(); st.State != Missing {
		t.Fatalf("before: %+v", st)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.Run(ctx)

	st := waitFor(t, m, func(s Status) bool { return s.State == Ready })
	if st.Version != "n9.1-1-gaaaaaaa" || st.Update || st.Error != nil {
		t.Fatalf("installed: %+v", st)
	}
	mu.Lock()
	if installs != 1 {
		t.Errorf("Installed ran %d times", installs)
	}
	mu.Unlock()

	// A new build of the series: the next check offers it, Update installs
	// it and moves the old programs aside.
	builds.publish(t, "n9.1-2-gbbbbbbb")
	if err := m.check(ctx); err != nil {
		t.Fatal(err)
	}
	if !m.Status().Update {
		t.Fatal("new build not offered")
	}
	if err := m.Update(); err != nil {
		t.Fatal(err)
	}
	if st := m.Status(); st.State != Downloading && st.Version != "n9.1-2-gbbbbbbb" {
		t.Errorf("after Update returned: %+v", st)
	}
	waitFor(t, m, func(s Status) bool { return s.State == Ready && s.Version == "n9.1-2-gbbbbbbb" && !s.Update })
	old, _ := filepath.Glob(filepath.Join(dir, "ff*.old-*.exe"))
	if len(old) != 2 {
		t.Fatalf("old programs: %v", old)
	}
	m.removeOld()
	if old, _ := filepath.Glob(filepath.Join(dir, "ff*.old-*.exe")); len(old) != 0 {
		t.Fatalf("old programs left: %v", old)
	}
	if err := m.check(ctx); err != nil || m.Status().Update {
		t.Fatalf("after update: %v %+v", err, m.Status())
	}
}

func TestProgramsPlacedByHandAreOfferedTheManagedBuild(t *testing.T) {
	builds := &buildServer{}
	builds.publish(t, "n9.1-1-gaaaaaaa")
	srv := httptest.NewServer(builds)
	defer srv.Close()
	m, dir := newManager(t, srv.URL, nil)
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if err := os.WriteFile(filepath.Join(dir, Program(name)), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	m = New(m.opts)
	if err := m.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := m.Status(); st.State != Ready || !st.Update {
		t.Fatalf("status: %+v", st)
	}
	if builds.downloads != 0 {
		t.Error("programs that are there are not replaced unasked")
	}
}

func TestBadDownloadIsDiscarded(t *testing.T) {
	builds := &buildServer{}
	builds.publish(t, "n9.1-1-gaaaaaaa")
	builds.checksum = "ffff"
	srv := httptest.NewServer(builds)
	defer srv.Close()
	m, dir := newManager(t, srv.URL, func() { t.Error("Installed ran for a bad download") })

	err := m.install(context.Background())
	if !errors.Is(err, ErrChecksum) {
		t.Fatalf("err = %v", err)
	}
	if st := m.Status(); st.State != Failed || st.Error != ErrChecksum {
		t.Fatalf("status: %+v", st)
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatalf("files left: %v", files)
	}
	if files, _ := os.ReadDir(m.opts.WorkDir); len(files) != 0 {
		t.Fatalf("download left: %v", files)
	}
}

// Builds that no longer include hako's series say so, rather than a
// download failing every hour.
func TestSeriesGone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("0000  ffmpeg-n9.9-latest-win64-gpl-9.9.zip\n"))
	}))
	defer srv.Close()
	m, _ := newManager(t, srv.URL, nil)
	if err := m.check(t.Context()); !errors.Is(err, ErrSeriesGone) {
		t.Fatalf("check: %v", err)
	}
	if st := m.Status(); st.Error != ErrSeriesGone {
		t.Fatalf("status after check: %+v", st)
	}
	go m.Run(t.Context())
	if err := m.Update(); err != nil {
		t.Fatal(err)
	}
	st := waitFor(t, m, func(s Status) bool { return s.State == Failed })
	if st.Error != ErrSeriesGone {
		t.Fatalf("status after update: %+v", st)
	}
}

// A failed update leaves the programs that worked, ready, and says why.
func TestFailedUpdateKeepsReady(t *testing.T) {
	builds := &buildServer{}
	builds.publish(t, "n9.1-1-gaaaaaaa")
	srv := httptest.NewServer(builds)
	defer srv.Close()
	m, _ := newManager(t, srv.URL, nil)
	if err := m.install(t.Context()); err != nil {
		t.Fatal(err)
	}
	builds.publish(t, "n9.1-2-gbbbbbbb")
	builds.mu.Lock()
	builds.checksum = "ffff"
	builds.mu.Unlock()
	if err := m.install(t.Context()); !errors.Is(err, ErrChecksum) {
		t.Fatalf("err = %v", err)
	}
	if st := m.Status(); st.State != Ready || st.Version != "n9.1-1-gaaaaaaa" || st.Error != ErrChecksum {
		t.Fatalf("status: %+v", st)
	}
}

// One program swapped in alone is put back.
func TestSwapPutsBackAlone(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("ffmpeg.exe", "old ffmpeg")
	write("ffmpeg.exe.new", "new ffmpeg")
	old, err := swapIn(filepath.Join(dir, "ffmpeg.exe"))
	if err != nil {
		t.Fatal(err)
	}
	if err := swapBack(filepath.Join(dir, "ffmpeg.exe"), old); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "ffmpeg.exe")); string(b) != "old ffmpeg" {
		t.Fatalf("ffmpeg.exe = %q", b)
	}
}
