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
	"testing"
	"time"
)

// fakeGitHub serves a release tag with hako.exe and its checksums.
func fakeGitHub(t *testing.T, tag string, exe []byte, sum string) *httptest.Server {
	t.Helper()
	if sum == "" {
		h := sha256.Sum256(exe)
		sum = hex.EncodeToString(h[:])
	}
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/latest", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"tag_name":%q,"html_url":"https://example.com/%s","assets":[
			{"name":"hako.exe","browser_download_url":"%s/hako.exe"},
			{"name":"checksums.txt","browser_download_url":"%s/checksums.txt"}]}`, tag, tag, srv.URL, srv.URL)
	})
	mux.HandleFunc("/hako.exe", func(w http.ResponseWriter, _ *http.Request) { w.Write(exe) })
	mux.HandleFunc("/checksums.txt", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "%s  hako.exe\n", sum)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func waitState(t *testing.T, m *Manager, want string) Status {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if st := m.Status(); st.State == want {
			return st
		}
	}
	t.Fatalf("state = %q, want %q", m.Status().State, want)
	return Status{}
}

func TestInstall(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "hako.exe")
	os.WriteFile(exe, []byte("old"), 0o755)
	srv := fakeGitHub(t, "v1.3.0", []byte("new"), "")

	var restartedFrom string
	m := New(Options{Current: "v1.2.9", Exe: exe, APIURL: srv.URL + "/latest",
		Restart: func(previous string) error { restartedFrom = previous; return nil }})
	if err := m.Install(context.Background()); !errors.Is(err, ErrNone) {
		t.Fatalf("install before a check = %v, want ErrNone", err)
	}
	if err := m.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	st := m.Status()
	if !st.Update || st.Latest != "v1.3.0" || st.URL != "https://example.com/v1.3.0" || !st.Installable {
		t.Fatalf("status = %+v", st)
	}
	if err := m.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, Restarting)
	if b, _ := os.ReadFile(exe); string(b) != "new" {
		t.Errorf("hako.exe = %q, want the new one", b)
	}
	if b, _ := os.ReadFile(restartedFrom); string(b) != "old" {
		t.Errorf("restart got %q holding %q, want the old file", restartedFrom, b)
	}

	// The next start removes the old file and reports nothing wrong.
	m = New(Options{Current: "v1.3.0", Exe: exe})
	if st := m.Status(); st.State != Idle || st.Error != nil || st.Installable {
		t.Errorf("after restart: %+v", st)
	}
	if _, err := os.Stat(restartedFrom); !os.IsNotExist(err) {
		t.Errorf("old file still there: %v", err)
	}
}

func TestInstallChecksumMismatch(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "hako.exe")
	os.WriteFile(exe, []byte("old"), 0o755)
	srv := fakeGitHub(t, "v1.3.0", []byte("tampered"), "0000")
	m := New(Options{Current: "v1.2.9", Exe: exe, APIURL: srv.URL + "/latest",
		Restart: func(string) error { t.Error("restarted on a bad download"); return nil }})
	if err := m.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := m.Install(context.Background()); err != nil {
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
	m := New(Options{Current: "v1.2.9", Exe: exe, APIURL: srv.URL + "/latest",
		Restart: func(string) error { return errors.New("no service") }})
	m.Check(context.Background())
	m.Install(context.Background())
	waitState(t, m, Failed)
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Errorf("hako.exe = %q, want the old one back", b)
	}
}

func TestRolledBackIsReported(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "hako.exe")
	os.WriteFile(exe, []byte("old"), 0o755)
	os.WriteFile(FailedName(exe), []byte("new"), 0o755)
	m := New(Options{Current: "v1.2.9", Exe: exe})
	if st := m.Status(); st.State != Failed || st.Error != ErrRolledBack {
		t.Errorf("status = %+v, want rolled back", st)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 1 {
		t.Errorf("files left: %v", left)
	}
}

func TestNotInstallableOrNotNewer(t *testing.T) {
	srv := fakeGitHub(t, "v1.2.9", []byte("same"), "")
	exe := filepath.Join(t.TempDir(), "hako.exe")
	m := New(Options{Current: "v1.2.9", Exe: exe, APIURL: srv.URL + "/latest"})
	if err := m.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := m.Status(); st.Update {
		t.Error("the same version is offered as an update")
	}
	if err := m.Install(context.Background()); !errors.Is(err, ErrNotInstallable) {
		t.Errorf("install without a service = %v", err)
	}

	// A development build never looks.
	dev := New(Options{Current: "dev", Exe: exe, APIURL: srv.URL + "/latest"})
	dev.Check(context.Background())
	if st := dev.Status(); st.Latest != "" {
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
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
