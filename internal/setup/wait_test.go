package setup

import (
	"testing"
	"time"
)

func TestWaitAnswer(t *testing.T) {
	const ms = time.Millisecond
	// says returns a status that answers as each of answers in turn, the
	// last for good; "" is no answer, "s" starting, "v" the version up.
	says := func(answers ...string) func() (hakoStatus, bool) {
		i := 0
		return func() (hakoStatus, bool) {
			a := answers[min(i, len(answers)-1)]
			i++
			switch a {
			case "":
				return hakoStatus{}, false
			case "old":
				return hakoStatus{Version: "v1"}, true
			}
			return hakoStatus{Version: "v2", Starting: a == "s"}, true
		}
	}
	never := func() bool { return false }
	for _, c := range []struct {
		name    string
		answers []string
		stopped func() bool
		want    bool
	}{
		{"up at once", []string{"v"}, never, true},
		{"silent, then up", []string{"", "", "v"}, never, true},
		{"starting longer than silent", []string{"", "s", "s", "s", "s", "s", "s", "s", "v"}, never, true},
		{"never answers", []string{""}, never, false},
		{"the old version still answering", []string{"old"}, never, false},
		{"starting for ever", []string{"s"}, never, false},
		{"stopped", []string{"s"}, func() bool { return true }, false},
	} {
		got := waitAnswer(says(c.answers...), c.stopped, "v2", 3*ms, 40*ms, ms)
		if got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
