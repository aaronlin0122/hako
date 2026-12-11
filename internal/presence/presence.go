// Package presence knows whether anyone is using hako right now: watching an
// episode, uploading or downloading. An update waits until nobody is.
package presence

import (
	"sync"
	"time"
)

// Window is how long a sign of use counts. Players save progress every ten
// seconds and uploads send a piece every few, so a minute without one means
// the person stopped (or paused).
const Window = time.Minute

// Tracker counts recent and running uses.
type Tracker struct {
	mu      sync.Mutex
	seen    map[string]time.Time
	running int
	now     func() time.Time
}

// New returns an empty Tracker.
func New() *Tracker {
	return &Tracker{seen: map[string]time.Time{}, now: time.Now}
}

// Touch records a sign of use by key, such as one person watching.
func (t *Tracker) Touch(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.seen[key] = t.now()
}

// Begin records a use that lasts until the returned func is called, such as
// a download.
func (t *Tracker) Begin() (end func()) {
	t.mu.Lock()
	t.running++
	t.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			t.mu.Lock()
			t.running--
			t.mu.Unlock()
		})
	}
}

// Active is how many uses are under way: keys touched within Window, and
// running ones.
func (t *Tracker) Active() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	cutoff := t.now().Add(-Window)
	n := t.running
	for k, at := range t.seen {
		if at.Before(cutoff) {
			delete(t.seen, k)
			continue
		}
		n++
	}
	return n
}
