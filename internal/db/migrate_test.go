package db

import (
	"path/filepath"
	"testing"
)

func TestBehind(t *testing.T) {
	conn, err := Connect(filepath.Join(t.TempDir(), "hako.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// A new database is not behind: there is nothing to keep.
	if behind, err := Behind(conn); err != nil || behind {
		t.Fatalf("new database: behind = %v, %v", behind, err)
	}
	if err := Migrate(conn); err != nil {
		t.Fatal(err)
	}
	if behind, err := Behind(conn); err != nil || behind {
		t.Fatalf("up to date: behind = %v, %v", behind, err)
	}
	// One from an older hako is.
	all, err := steps()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`DELETE FROM schema_migrations WHERE version = ?`, all[len(all)-1].version); err != nil {
		t.Fatal(err)
	}
	if behind, err := Behind(conn); err != nil || !behind {
		t.Fatalf("older schema: behind = %v, %v", behind, err)
	}
}
