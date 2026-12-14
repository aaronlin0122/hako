package api

import (
	"reflect"
	"testing"
)

func TestSessionTokens(t *testing.T) {
	for _, c := range []struct {
		name   string
		header string
		want   []sessionCredential
	}{
		{"one", "hako_session=a", []sessionCredential{{"a", false}}},
		{"host-only first", "hako_session=planted; __Host-hako_session=mine", []sessionCredential{{"mine", true}, {"planted", false}}},
		{"every plain one", "hako_session=planted; hako_session=mine", []sessionCredential{{"planted", false}, {"mine", false}}},
		{"a malformed cookie hides nothing", "a@b=1; hako_session=mine", []sessionCredential{{"mine", false}}},
		{"none", "other=1", nil},
		{"bounded", "hako_session=1; hako_session=2; hako_session=3; hako_session=4; hako_session=5",
			[]sessionCredential{{"1", false}, {"2", false}, {"3", false}, {"4", false}}},
	} {
		if got := sessionTokens(c.header); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSessionCookieOverHTTPS(t *testing.T) {
	if c := newSessionCookie("t", true); c.Name != hostSessionCookie || c.Path != "/" || c.Domain != "" || !c.Secure {
		t.Errorf("HTTPS cookie %+v is not a valid __Host- cookie", c)
	}
	if c := newSessionCookie("t", false); c.Name != sessionCookie || c.Secure {
		t.Errorf("plain HTTP cookie %+v", c)
	}
	if got := clearedSessionCookies(true); len(got) != 2 || got[0].Name != hostSessionCookie || got[1].Name != sessionCookie {
		t.Errorf("logging out over HTTPS clears %v", got)
	}
}
