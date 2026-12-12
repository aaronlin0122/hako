package main

import "testing"

func TestParse(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want [4]uint16
		ok   bool
	}{
		{"v1.2.3", [4]uint16{1, 2, 3, 0}, true},
		{"0.103.10", [4]uint16{0, 103, 10, 0}, true},
		{"v0.0.0", [4]uint16{}, true},
		{"v1.2", [4]uint16{}, false},
		{"v1.2.3.4", [4]uint16{}, false},
		{"v1.x.3", [4]uint16{}, false},
		{"v1.2.70000", [4]uint16{}, false},
		{"", [4]uint16{}, false},
	} {
		got, err := parse(tc.in)
		if (err == nil) != tc.ok {
			t.Errorf("parse(%q) error = %v, want ok %v", tc.in, err, tc.ok)
			continue
		}
		if tc.ok && got != tc.want {
			t.Errorf("parse(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
