package auth

import (
	"slices"
	"sync"
)

// attempts lets one password or code check at a time run per lock key. A
// check reads the failures so far, runs, then counts its own: without
// this, a burst of guesses sent at once would all pass the first step
// before any of them was counted.
type attempts struct {
	mu   sync.Mutex
	held map[string]*attempt
}

type attempt struct {
	sync.Mutex
	waiting int
}

// lock takes the keys' turn, in one order so two checks never wait on each
// other, and returns what gives it back.
func (a *attempts) lock(keys []lockKey) (unlock func()) {
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = k.key
	}
	slices.Sort(names)
	names = slices.Compact(names)
	taken := make([]*attempt, len(names))
	for i, name := range names {
		a.mu.Lock()
		if a.held == nil {
			a.held = map[string]*attempt{}
		}
		t := a.held[name]
		if t == nil {
			t = &attempt{}
			a.held[name] = t
		}
		t.waiting++
		a.mu.Unlock()
		t.Lock()
		taken[i] = t
	}
	return func() {
		for i := len(taken) - 1; i >= 0; i-- {
			taken[i].Unlock()
			a.mu.Lock()
			if taken[i].waiting--; taken[i].waiting == 0 {
				delete(a.held, names[i])
			}
			a.mu.Unlock()
		}
	}
}
