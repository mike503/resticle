package resticx

import "testing"

func TestCombineExit(t *testing.T) {
	if CombineExit(0, 0) != 0 {
		t.Fatal("all ok")
	}
	if CombineExit(0, 3) != 3 {
		t.Fatal("incomplete")
	}
	if CombineExit(3, 1) != 1 {
		t.Fatal("fatal beats incomplete")
	}
	if CombineExit(11, 3) != 11 {
		t.Fatal("locked")
	}
}
