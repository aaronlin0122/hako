package secret

import (
	"bytes"
	"testing"
)

func TestPasswordHashRoundTrip(t *testing.T) {
	const pw = "correct horse battery"
	h, err := HashPassword(t.Context(), pw)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := VerifyPassword(t.Context(), pw, h); !ok || err != nil {
		t.Fatalf("verify good = %v, %v", ok, err)
	}
	if ok, _ := VerifyPassword(t.Context(), "something else", h); ok {
		t.Fatal("wrong password verified")
	}
	if _, err := VerifyPassword(t.Context(), pw, "$bcrypt$nope"); err == nil {
		t.Fatal("malformed hash accepted")
	}
}

func TestToken(t *testing.T) {
	a, ha, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := NewToken()
	if a == b || len(a) != 43 {
		t.Fatalf("tokens %q %q", a, b)
	}
	if !bytes.Equal(ha, HashToken(a)) {
		t.Fatal("hash does not match")
	}
}
