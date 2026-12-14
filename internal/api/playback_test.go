package api

import (
	"testing"
	"time"
)

func TestWatchLogRecordsOncePerSitting(t *testing.T) {
	var l watchLog
	t0 := time.Unix(1_800_000_000, 0)
	if !l.first(1, 10, t0) {
		t.Fatal("the first watch is not recorded")
	}
	if l.first(1, 10, t0.Add(time.Minute)) {
		t.Error("progress a minute later is recorded again")
	}
	if !l.first(2, 10, t0.Add(time.Minute)) || !l.first(1, 11, t0.Add(time.Minute)) {
		t.Error("another person, or another episode, is not recorded")
	}
	// Progress every few minutes for an hour is still the one sitting.
	for at := 5 * time.Minute; at <= time.Hour; at += 5 * time.Minute {
		if l.first(1, 10, t0.Add(at)) {
			t.Fatalf("progress %v into a long watch is recorded again", at)
		}
	}
	if !l.first(1, 10, t0.Add(time.Hour+watchAgain)) {
		t.Error("watching again after a break is not recorded")
	}
}
