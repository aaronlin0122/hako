package library

import (
	"slices"
	"testing"
)

func TestNaturalCompare(t *testing.T) {
	names := []string{"第10話.mkv", "ep2.mkv", "第2話.mkv", "EP10.mkv", "ep02b.mkv", "ep1.mkv", "b", "A", "第1話.mkv", "v1.10", "v1.9"}
	slices.SortFunc(names, NaturalCompare)
	want := []string{"A", "b", "ep1.mkv", "ep2.mkv", "ep02b.mkv", "EP10.mkv", "v1.9", "v1.10", "第1話.mkv", "第2話.mkv", "第10話.mkv"}
	if !slices.Equal(names, want) {
		t.Fatalf("got %q\nwant %q", names, want)
	}
	if NaturalCompare("ep01", "ep1") != 0 || NaturalCompare("Ab", "aB") != 0 {
		t.Fatal("leading zeros and case should not tell names apart")
	}
}
