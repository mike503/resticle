package pattern

import (
	"path/filepath"
	"testing"
)

func TestMatcherNobackupComponent(t *testing.T) {
	m := NewMatcher([]string{"nobackup", "*.log", "!keep.log"})

	root := "/tmp/t"
	cases := []struct {
		path    string
		exclude bool
	}{
		{filepath.Join(root, "a", "nobackup"), true},
		{filepath.Join(root, "a", "nobackup", "x"), true}, // component match
		{filepath.Join(root, "a", "keep"), false},
		{filepath.Join(root, "b", "foo.nobackup"), false}, // not a full component named nobackup
		{filepath.Join(root, "c", "logs", "a.log"), true},
		{filepath.Join(root, "c", "logs", "keep.log"), false},
	}
	for _, tc := range cases {
		got := m.Excludes(tc.path)
		if got != tc.exclude {
			t.Errorf("Excludes(%s)=%v want %v (pattern=%q)", tc.path, got, tc.exclude, m.MatchingPattern(tc.path))
		}
	}
}

func TestMatcherAnchored(t *testing.T) {
	m := NewMatcher([]string{"/.thumbs", "/tmp/t2/home/mike/.cache"})
	if m.Excludes("/home/mike/.thumbs") {
		t.Fatal("/.thumbs must not match /home/mike/.thumbs")
	}
	if !m.Excludes("/tmp/t2/home/mike/.cache") {
		t.Fatal("anchored absolute path should match")
	}
}

func TestMatcherDoubleStar(t *testing.T) {
	m := NewMatcher([]string{"foo/**/bar"})
	if !m.Excludes("/x/foo/a/b/bar") {
		t.Fatal("expected foo/**/bar match")
	}
	if m.Excludes("/x/foo/a/b/baz") {
		t.Fatal("unexpected match")
	}
}
