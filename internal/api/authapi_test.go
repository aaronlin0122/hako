package api

import (
	"testing"
	"time"
)

func TestFailureLogBounded(t *testing.T) {
	var l failureLog
	now := time.Now()
	for i := range failuresLogged {
		if !l.allow("a", now) {
			t.Fatalf("failure %d from a not logged", i+1)
		}
	}
	if l.allow("a", now) {
		t.Fatal("a logged past its share")
	}
	if !l.allow("b", now) {
		t.Fatal("b not logged while a is over its share")
	}
	if !l.allow("a", now.Add(failureLogWindow)) {
		t.Fatal("a not logged in the next window")
	}
	for i := 0; l.allow(string(rune('c'+i%20))+string(rune(i)), now.Add(failureLogWindow)); i++ {
		if i > allFailuresLogged {
			t.Fatal("no bound on everyone's failures")
		}
	}
}
