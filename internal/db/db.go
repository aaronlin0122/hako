// Package db opens hako's SQLite database and applies schema migrations.
package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Open opens (creating if needed) the database at path and brings its schema
// up to date.
func Open(path string) (*sql.DB, error) {
	conn, err := Connect(path)
	if err != nil {
		return nil, err
	}
	if err := Migrate(conn); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

// Connect opens (creating if needed) the database at path as it is, for a
// caller that does something before Migrate.
func Connect(path string) (*sql.DB, error) {
	q := url.Values{}
	for _, p := range []string{
		"foreign_keys(1)",
		"journal_mode(WAL)",
		"busy_timeout(5000)",
		"synchronous(NORMAL)",
	} {
		q.Add("_pragma", p)
	}
	// A transaction takes the write lock when it begins, so one that reads
	// before it writes waits out a busy database instead of failing at
	// once when another connection wrote in between.
	q.Set("_txlock", "immediate")
	conn, err := sql.Open("sqlite", URI(path, q))
	if err != nil {
		return nil, err
	}
	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	return conn, nil
}

// URI is the SQLite URI of the database file at path with the given
// query, escaped so a path may hold any character.
func URI(path string, q url.Values) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p, RawQuery: q.Encode()}).String()
}

// Behind reports whether Migrate would change a database that holds data:
// a schema from an older hako. A new, empty database is not behind.
func Behind(conn *sql.DB) (bool, error) {
	current, err := applied(conn)
	if err != nil {
		return false, err
	}
	all, err := steps()
	if err != nil {
		return false, err
	}
	return current > 0 && all[len(all)-1].version > current, nil
}

// Ahead reports whether a newer hako has changed the database: it holds
// migrations this one does not know.
func Ahead(conn *sql.DB) (bool, error) {
	current, err := applied(conn)
	if err != nil {
		return false, err
	}
	all, err := steps()
	if err != nil {
		return false, err
	}
	return current > all[len(all)-1].version, nil
}

// applied is the last migration recorded; 0 for a database without any.
func applied(conn *sql.DB) (int, error) {
	var exists bool
	if err := conn.QueryRow(`SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations')`).
		Scan(&exists); err != nil || !exists {
		return 0, err
	}
	var current int
	err := conn.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&current)
	return current, err
}

// Optimize lets SQLite refresh the statistics its query planner uses,
// where the tables have changed enough to need it. Meant to run daily on a
// database that stays open for months.
func Optimize(ctx context.Context, conn *sql.DB) error {
	_, err := conn.ExecContext(ctx, `PRAGMA optimize`)
	return err
}

// step is one migration file.
type step struct {
	version int
	name    string
}

// steps lists the migration files in order.
func steps() ([]step, error) {
	entries, err := fs.ReadDir(migrations, "migrations")
	if err != nil {
		return nil, err
	}
	var out []step
	for _, e := range entries {
		num, _, ok := strings.Cut(e.Name(), "_")
		if !ok {
			return nil, fmt.Errorf("migration %s: name must start with a number and _", e.Name())
		}
		v, err := strconv.Atoi(num)
		if err != nil {
			return nil, fmt.Errorf("migration %s: %w", e.Name(), err)
		}
		out = append(out, step{v, e.Name()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}

// Migrate applies every migrations/NNNN_name.sql file whose number is higher
// than the last one recorded, each in its own transaction.
func Migrate(conn *sql.DB) error {
	if _, err := conn.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at INTEGER NOT NULL
	)`); err != nil {
		return err
	}
	current, err := applied(conn)
	if err != nil {
		return err
	}
	all, err := steps()
	if err != nil {
		return err
	}
	if last := all[len(all)-1].version; current > last {
		// A newer hako changed it, and this older one was put back: what
		// it adds may not keep the newer one's rules.
		slog.Warn("database is from a newer hako", "schema", current, "known", last)
	}
	for _, s := range all {
		if s.version <= current {
			continue
		}
		body, err := migrations.ReadFile("migrations/" + s.name)
		if err != nil {
			return err
		}
		tx, err := conn.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(body)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %s: %w", s.name, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (?, unixepoch())`, s.version); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
