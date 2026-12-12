package db

import (
	"path/filepath"
	"testing"
)

func TestFold(t *testing.T) {
	conn, err := Open(filepath.Join(t.TempDir(), "hako.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var same bool
	if err := conn.QueryRow(`SELECT fold('Ä.txt') = fold('ä.TXT') AND fold('ＡＢ') = fold('ａｂ') AND fold(NULL) IS NULL`).Scan(&same); err != nil || !same {
		t.Fatalf("fold: %v %v", same, err)
	}
}
