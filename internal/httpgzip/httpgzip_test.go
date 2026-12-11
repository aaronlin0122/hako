package httpgzip

import "testing"

func TestAcceptsGzip(t *testing.T) {
	for header, want := range map[string]bool{
		"":                        false,
		"gzip":                    true,
		"gzip, deflate, br, zstd": true,
		"br;q=1.0, GZIP;q=0.5":    true,
		"gzip;q=0":                false,
		"*":                       true,
		"identity":                false,
		"*;q=0, gzip":             true,
		"gzip;foo=1;q=0":          false,
		"gzip; q=0.000":           false,
		"*;q=0.5":                 true,
	} {
		if got := Accepts(header); got != want {
			t.Errorf("Accepts(%q) = %v, want %v", header, got, want)
		}
	}
}
