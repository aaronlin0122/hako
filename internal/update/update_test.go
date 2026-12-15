package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/secret"
)

const testToken = "github_pat_test"

// newManager gives opts a database and box of its own.
func newManager(t *testing.T, opts Options) *Manager {
	t.Helper()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "hako.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	box, err := secret.OpenBox(dir)
	if err != nil {
		t.Fatal(err)
	}
	opts.DB, opts.Box = conn, box
	if opts.Restart == nil {
		opts.Restart = func(string) error { return nil }
	}
	return New(opts)
}

// fakeGitHub serves a release tag with hako.exe and its checksums, to
// requests that carry testToken, as for a private repository.
func fakeGitHub(t *testing.T, tag string, exe []byte, sum string) *httptest.Server {
	t.Helper()
	if sum == "" {
		h := sha256.Sum256(exe)
		sum = hex.EncodeToString(h[:])
	}
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/latest", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(expiryHeader, "2027-01-10 08:00:00 UTC")
		fmt.Fprintf(w, `{"tag_name":%q,"html_url":"https://example.com/%s","assets":[
			{"name":"hako.exe","url":"%s/assets/1"},
			{"name":"checksums.txt","url":"%s/assets/2"}]}`, tag, tag, srv.URL, srv.URL)
	})
	mux.HandleFunc("/assets/1", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/octet-stream" {
			http.Error(w, "json", http.StatusBadRequest)
			return
		}
		w.Write(exe)
	})
	mux.HandleFunc("/assets/2", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "%s  hako.exe\n", sum)
	})
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			http.NotFound(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func waitState(t *testing.T, m *Manager, want string) Status {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if st := m.Status(context.Background()); st.State == want {
			return st
		}
	}
	t.Fatalf("state = %q, want %q", m.Status(context.Background()).State, want)
	return Status{}
}

// withToken checks for and returns a manager that has the token set.
func withToken(t *testing.T, opts Options) *Manager {
	t.Helper()
	m := newManager(t, opts)
	if err := m.SetToken(context.Background(), testToken); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestInstall(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	exe := filepath.Join(dir, "hako.exe")
	os.WriteFile(exe, []byte("old"), 0o755)
	srv := fakeGitHub(t, "v1.3.0", []byte("new"), "")

	var restartedFrom string
	m := newManager(t, Options{Current: "v1.2.9", Exe: exe, APIURL: srv.URL + "/latest",
		Restart: func(previous string) error { restartedFrom = previous; return nil }})
	if err := m.Install(ctx, false); !errors.Is(err, ErrNone) {
		t.Fatalf("install before a check = %v, want ErrNone", err)
	}
	// Without a token the private repository is not shown.
	if err := m.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if st := m.Status(ctx); !st.TokenNeeded || st.Update || st.TokenSet {
		t.Fatalf("without a token: %+v", st)
	}
	if err := m.SetToken(ctx, "wrong"); !errors.Is(err, ErrTokenRejected) {
		t.Fatalf("wrong token = %v", err)
	}
	if err := m.SetToken(ctx, " "+testToken+" "); err != nil {
		t.Fatal(err)
	}
	st := m.Status(ctx)
	if !st.Update || st.Latest != "v1.3.0" || st.URL != "https://example.com/v1.3.0" || !st.TokenSet || st.TokenNeeded {
		t.Fatalf("status = %+v", st)
	}
	if want := time.Date(2027, 1, 10, 8, 0, 0, 0, time.UTC); !st.TokenExpires.Equal(want) {
		t.Errorf("expires = %v, want %v", st.TokenExpires, want)
	}
	if st.TokenExpiring(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) || !st.TokenExpiring(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Error("expiry warning should start two weeks ahead")
	}

	if err := m.Install(ctx, false); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, Restarting)
	if b, _ := os.ReadFile(exe); string(b) != "new" {
		t.Errorf("hako.exe = %q, want the new one", b)
	}
	if b, _ := os.ReadFile(restartedFrom); string(b) != "old" {
		t.Errorf("restart got %q holding %q, want the old file", restartedFrom, b)
	}

	// The next start keeps the old file, which a rollback may still need
	// (see TestJustReplacedIsKept), and reports nothing wrong.
	m = newManager(t, Options{Current: "v1.3.0", Exe: exe})
	if st := m.Status(ctx); st.State != Idle || st.Error != nil {
		t.Errorf("after restart: %+v", st)
	}

	// Removing the token.
	if err := withToken(t, Options{Current: "v1.2.9", Exe: exe, APIURL: srv.URL + "/latest"}).SetToken(ctx, ""); err != nil {
		t.Fatal(err)
	}
}

func TestInstallWaitsUntilNobodyWatches(t *testing.T) {
	ctx := context.Background()
	defer func(d time.Duration) { waitPoll = d }(waitPoll)
	waitPoll = 10 * time.Millisecond
	dir := t.TempDir()
	exe := filepath.Join(dir, "hako.exe")
	os.WriteFile(exe, []byte("old"), 0o755)
	srv := fakeGitHub(t, "v1.3.0", []byte("new"), "")

	var active atomic.Int32
	active.Store(2)
	restarted := make(chan struct{}, 2)
	opts := Options{Current: "v1.2.9", Exe: exe, APIURL: srv.URL + "/latest", Active: func() int { return int(active.Load()) },
		Restart: func(string) error { restarted <- struct{}{}; return nil }}
	m := withToken(t, opts)
	if err := m.Install(ctx, false); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, Waiting)
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Fatal("replaced while people were watching")
	}
	active.Store(0)
	waitState(t, m, Restarting)
	if b, _ := os.ReadFile(exe); string(b) != "new" {
		t.Fatalf("hako.exe = %q after the wait", b)
	}

	// "Now" ends a wait at once.
	os.WriteFile(exe, []byte("old"), 0o755)
	active.Store(1)
	m = withToken(t, opts)
	if err := m.Install(ctx, false); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, Waiting)
	if err := m.Install(ctx, true); err != nil {
		t.Fatalf("install now while waiting: %v", err)
	}
	waitState(t, m, Restarting)
	if b, _ := os.ReadFile(exe); string(b) != "new" {
		t.Fatalf("hako.exe = %q after going now", b)
	}
}

func TestInstallChecksumMismatch(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	exe := filepath.Join(dir, "hako.exe")
	os.WriteFile(exe, []byte("old"), 0o755)
	srv := fakeGitHub(t, "v1.3.0", []byte("tampered"), "0000")
	m := withToken(t, Options{Current: "v1.2.9", Exe: exe, APIURL: srv.URL + "/latest",
		Restart: func(string) error { t.Error("restarted on a bad download"); return nil }})
	if err := m.Install(ctx, false); err != nil {
		t.Fatal(err)
	}
	st := waitState(t, m, Failed)
	if st.Error != ErrChecksum {
		t.Errorf("error = %v, want ErrChecksum", st.Error)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Errorf("hako.exe = %q, want it untouched", b)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 1 {
		t.Errorf("files left: %v", left)
	}
}

func TestRestartFailurePutsOldBack(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "hako.exe")
	os.WriteFile(exe, []byte("old"), 0o755)
	srv := fakeGitHub(t, "v1.3.0", []byte("new"), "")
	m := withToken(t, Options{Current: "v1.2.9", Exe: exe, APIURL: srv.URL + "/latest",
		Restart: func(string) error { return errors.New("no service") }})
	m.Install(context.Background(), false)
	waitState(t, m, Failed)
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Errorf("hako.exe = %q, want the old one back", b)
	}
}

// A download that does not run, or says it is another version, is not put
// in place, and leaves nothing behind.
func TestUpdateThatDoesNotStart(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "hako.exe")
	os.WriteFile(exe, []byte("old"), 0o755)
	srv := fakeGitHub(t, "v1.3.0", []byte("new"), "")
	var checked, tag string
	restarted := false
	m := withToken(t, Options{Current: "v1.2.9", Exe: exe, APIURL: srv.URL + "/latest",
		Check: func(_ context.Context, path, want string) error {
			b, _ := os.ReadFile(path)
			checked, tag = string(b), want
			return errors.New(`it says it is "v1.2.9"`)
		},
		Restart: func(string) error { restarted = true; return nil }})
	m.Install(context.Background(), false)
	waitState(t, m, Failed)
	if st := m.Status(context.Background()); st.Error != ErrDoesNotStart {
		t.Errorf("status = %+v", st)
	}
	if checked != "new" || tag != "v1.3.0" || restarted {
		t.Errorf("checked %q as %q, restarted %v", checked, tag, restarted)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Errorf("hako.exe = %q", b)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 1 {
		t.Errorf("files left: %v", left)
	}
}

func TestRolledBackIsReported(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "hako.exe")
	os.WriteFile(exe, []byte("old"), 0o755)
	os.WriteFile(FailedName(exe), []byte("new"), 0o755)
	m := newManager(t, Options{Current: "v1.2.9", Exe: exe})
	if st := m.Status(context.Background()); st.State != Failed || st.Error != ErrRolledBack {
		t.Errorf("status = %+v, want rolled back", st)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 1 {
		t.Errorf("files left: %v", left)
	}
}

func TestJustReplacedIsKept(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "hako.exe")
	os.WriteFile(exe, []byte("new"), 0o755)
	// Replaced just now: the new one starting may yet be rolled back onto it.
	fresh := OldName(exe)
	os.WriteFile(fresh, []byte("old"), 0o755)
	stale := strings.TrimSuffix(exe, ".exe") + ".old-" + time.Now().Add(-keepOld-time.Minute).Format(oldStamp) + ".exe"
	os.WriteFile(stale, []byte("older"), 0o755)
	newManager(t, Options{Current: "v1.3.0", Exe: exe})
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("the file just replaced is gone: %v", err)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("an old replaced file is kept")
	}
}

func TestNotNewer(t *testing.T) {
	ctx := context.Background()
	srv := fakeGitHub(t, "v1.2.9", []byte("same"), "")
	exe := filepath.Join(t.TempDir(), "hako.exe")
	m := withToken(t, Options{Current: "v1.2.9", Exe: exe, APIURL: srv.URL + "/latest"})
	if st := m.Status(ctx); st.Update || st.Latest != "v1.2.9" {
		t.Errorf("the same version is offered as an update: %+v", st)
	}
	if err := m.Install(ctx, false); !errors.Is(err, ErrNone) {
		t.Errorf("install = %v, want ErrNone", err)
	}

	// A development build never looks.
	dev := newManager(t, Options{Current: "dev", Exe: exe, APIURL: srv.URL + "/latest"})
	dev.Check(ctx)
	if st := dev.Status(ctx); st.Latest != "" || st.TokenNeeded {
		t.Errorf("dev build checked: %+v", st)
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"v1.2.10", "v1.2.9", true},
		{"v2.0.0", "v1.9.9", true},
		{"v1.2.9", "v1.2.9", false},
		{"v1.2.8", "v1.2.9", false},
		{"v1.3.0", "dev", false},
		{"1.3.0", "v1.2.0", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestPrepareFailureStopsUpdate(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "hako.exe")
	os.WriteFile(exe, []byte("old"), 0o755)
	srv := fakeGitHub(t, "v1.3.0", []byte("new"), "")
	stop := errors.New("backup failed")
	m := withToken(t, Options{Current: "v1.2.9", Exe: exe, APIURL: srv.URL + "/latest",
		Prepare: func(context.Context) error { return stop },
		Restart: func(string) error { t.Error("restarted after a failed backup"); return nil }})
	m.Install(context.Background(), false)
	waitState(t, m, Failed)
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Errorf("hako.exe = %q, want it untouched", b)
	}
}
