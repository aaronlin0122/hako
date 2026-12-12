package auth

import (
	"context"
	"errors"
	"testing"
)

// A check waiting for its turn gives up when its request ends, and leaves
// nothing behind.
func TestAttemptsGiveUp(t *testing.T) {
	var a attempts
	keys := []lockKey{{key: "ip:203.0.113.9"}, {key: "user:mei"}}
	unlock, err := a.lock(t.Context(), keys[1:])
	if err != nil {
		t.Fatal(err)
	}
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := a.lock(gone, keys); !errors.Is(err, context.Canceled) {
		t.Fatalf("waiting with the request gone: %v", err)
	}
	// The address it took first is free again.
	other, err := a.lock(t.Context(), keys[:1])
	if err != nil {
		t.Fatal(err)
	}
	other()
	unlock()
	if len(a.held) != 0 {
		t.Fatalf("left behind: %v", a.held)
	}
}
