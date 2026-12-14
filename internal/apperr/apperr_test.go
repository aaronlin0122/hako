package apperr

import (
	"errors"
	"fmt"
	"testing"
)

var errSample = New(Conflict, "test_sample")

func TestWithKeepsIdentityAndParams(t *testing.T) {
	e := errSample.With("count", 2).With("name", "a.mkv")
	if !errors.Is(e, errSample) || e.Params["count"] != 2 || e.Params["name"] != "a.mkv" || errSample.Params != nil {
		t.Fatalf("With: %+v", e)
	}
	wrapped := fmt.Errorf("placing: %w", e)
	got, ok := From(wrapped)
	if !ok || got != e {
		t.Fatalf("From = %v, %v", got, ok)
	}
	if _, ok := From(errors.New("plain")); ok {
		t.Fatal("a plain error has no code")
	}
}

func TestEncodeDecode(t *testing.T) {
	if got := Decode(Encode(errSample)); got != errSample {
		t.Errorf("round trip without params = %v", got)
	}
	got := Decode(Encode(errSample.With("count", 2)))
	if !errors.Is(got, errSample) || got.Params["count"] != float64(2) {
		t.Errorf("round trip with params = %+v", got)
	}
	if Decode(Encode(errors.New("plain"))) != ErrInternal || Decode("壞掉了") != ErrInternal ||
		Decode(`{"code":"no_such_code"}`) != ErrInternal {
		t.Error("unknown errors should read as internal")
	}
}

func TestCodesAreUnique(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("a second New with the same code should panic")
		}
	}()
	New(Invalid, "test_sample")
}

func TestNames(t *testing.T) {
	if got := Names([]string{"a", "b"}); got != "a, b" {
		t.Errorf("two: %q", got)
	}
	names := []string{"a", "b", "c", "d", "e"}
	if got := Names(names); got != "a, b, c, …" {
		t.Errorf("five: %q", got)
	}
	if names[3] != "d" {
		t.Error("Names changed its argument")
	}
}
