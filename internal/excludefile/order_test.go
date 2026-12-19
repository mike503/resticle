package excludefile

import (
	"reflect"
	"testing"

	"github.com/mike503/resticle/internal/pattern"
)

func TestOrderLinesCarveOut(t *testing.T) {
	in := []string{
		"!/data/keep",
		"# note",
		"/data/*",
		"/data/keep/*",
		"!/data/keep/needed",
		"/data/*",
		"",
		"# note",
	}
	got := OrderLines(in)
	want := []string{
		"# note",
		"",
		"/data/*",
		"!/data/keep",
		"/data/keep/*",
		"!/data/keep/needed",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
}

func TestOrderLinesKeepsCarveOutSemantics(t *testing.T) {
	in := []string{
		"!/home/mike/.config/kopia-warm/config",
		"/home/mike/.config/kopia-warm/*",
		"!/home/mike/.config/kopia-warm",
		"/home/mike/.config/*",
	}
	ordered := OrderLines(in)
	m := pattern.NewMatcher(ordered)
	cases := map[string]bool{
		"/home/mike/.config":                   false,
		"/home/mike/.config/other":             true,
		"/home/mike/.config/kopia-warm":        false,
		"/home/mike/.config/kopia-warm/cache":  true,
		"/home/mike/.config/kopia-warm/config": false,
	}
	for p, want := range cases {
		if got := m.Excludes(p); got != want {
			t.Errorf("after order Excludes(%s)=%v want %v (lines=%v)", p, got, want, ordered)
		}
	}
}

func TestOrderLinesBangAfterGlob(t *testing.T) {
	got := OrderLines([]string{"!keep.log", "*.log"})
	want := []string{"*.log", "!keep.log"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
}
