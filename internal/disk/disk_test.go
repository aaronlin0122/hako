package disk

import "testing"

func TestSameVolume(t *testing.T) {
	dir := t.TempDir()
	same, err := SameVolume(dir, dir)
	if err != nil || !same {
		t.Fatalf("SameVolume(dir, dir) = %v, %v", same, err)
	}
	if _, err := SameVolume(dir, dir+"/missing"); err == nil {
		t.Error("missing path gave no error")
	}
}
