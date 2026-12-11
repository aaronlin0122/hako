package db

import (
	"context"
	"path/filepath"
	"testing"
)

func TestOptimize(t *testing.T) {
	conn, err := Open(filepath.Join(t.TempDir(), "hako.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := Optimize(context.Background(), conn); err != nil {
		t.Fatal(err)
	}
}
