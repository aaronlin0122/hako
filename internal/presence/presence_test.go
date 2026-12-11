package presence

import (
	"testing"
	"time"
)

func TestTracker(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	tr := New()
	tr.now = func() time.Time { return now }
	if tr.Active() != 0 {
		t.Fatal("a new tracker is not idle")
	}

	tr.Touch("watch:1")
	tr.Touch("watch:1")
	tr.Touch("upload:2")
	if n := tr.Active(); n != 2 {
		t.Fatalf("active = %d, want 2 (one per key)", n)
	}
	end := tr.Begin()
	if n := tr.Active(); n != 3 {
		t.Fatalf("active with a download = %d, want 3", n)
	}

	now = now.Add(Window + time.Second)
	if n := tr.Active(); n != 1 {
		t.Fatalf("after the window = %d, want only the running download", n)
	}
	end()
	end() // twice is harmless
	if n := tr.Active(); n != 0 {
		t.Fatalf("after the download ended = %d", n)
	}
}
