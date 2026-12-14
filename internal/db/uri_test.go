package db

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestURI(t *testing.T) {
	ro := url.Values{"mode": {"ro"}}
	for in, want := range map[string]string{
		"/data/backups/a.db": "file:///data/backups/a.db?mode=ro",
		"C:/備份/a.db":         "file:///C:/%E5%82%99%E4%BB%BD/a.db?mode=ro",
		"//nas/share/a.db":   "file:////nas/share/a.db?mode=ro",
		"/x/50% off?#/a.db":  "file:///x/50%25%20off%3F%23/a.db?mode=ro",
	} {
		if got := URI(in, ro); got != want {
			t.Errorf("URI(%q) = %q, want %q", in, got, want)
		}
	}
}

// A data folder whose name SQLite would otherwise decode or cut short
// holds the database itself, not a file beside it.
func TestConnectOddFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "50% off?#")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "hako.db")
	conn, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("database not where asked: %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(dir)); len(entries) != 1 {
		t.Errorf("files beside the data folder: %v", entries)
	}
}
