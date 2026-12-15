package api

import (
	"fmt"
	"testing"
	"time"
)

func TestDownloadLog(t *testing.T) {
	var l downloadLog
	now := time.Unix(1_700_000_000, 0)
	if !l.first("a", now) {
		t.Fatal("a first download was not counted")
	}
	if l.first("a", now.Add(downloadAgain-time.Second)) {
		t.Fatal("the same download soon after was counted again")
	}
	if !l.first("b", now) {
		t.Fatal("another download was not counted")
	}
	if !l.first("a", now.Add(downloadAgain)) {
		t.Fatal("the same download later was not counted")
	}

	// Full, a new download waits until old ones are forgotten.
	var full downloadLog
	for i := range maxDownloadsKept {
		full.first(fmt.Sprint(i), now)
	}
	if full.first("new", now.Add(time.Minute)) {
		t.Fatal("counted past the limit")
	}
	if !full.first("new", now.Add(downloadAgain)) || len(full.last) != 1 {
		t.Fatalf("old downloads not forgotten: %d kept", len(full.last))
	}
}
