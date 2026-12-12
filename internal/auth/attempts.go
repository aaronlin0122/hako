package auth

import (
	"context"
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
	turn    chan struct{}
	waiting int
}

// lock takes the keys' turn, in one order so two checks never wait on each
// other, and returns what gives it back. It gives up when ctx ends.
func (a *attempts) lock(ctx context.Context, keys []lockKey) (unlock func(), err error) {
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = k.key
	}
	slices.Sort(names)
	names = slices.Compact(names)
	taken := make([]*attempt, 0, len(names))
	leave := func(name string, t *attempt) {
		a.mu.Lock()
		if t.waiting--; t.waiting == 0 {
			delete(a.held, name)
		}
		a.mu.Unlock()
	}
	unlock = func() {
		for i := len(taken) - 1; i >= 0; i-- {
			<-taken[i].turn
			leave(names[i], taken[i])
		}
	}
	for _, name := range names {
		a.mu.Lock()
		if a.held == nil {
			a.held = map[string]*attempt{}
		}
		t := a.held[name]
		if t == nil {
			t = &attempt{turn: make(chan struct{}, 1)}
			a.held[name] = t
		}
		t.waiting++
		a.mu.Unlock()
		select {
		case t.turn <- struct{}{}:
			taken = append(taken, t)
		case <-ctx.Done():
			leave(name, t)
			unlock()
			return nil, ctx.Err()
		}
	}
	return unlock, nil
}
