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

func TestNegationCannotBeatLaterParentExclude(t *testing.T) {
	// Leading ! does not help: a later absolute parent path still matches
	// as a prefix of descendants (restic + our matcher).
	m := NewMatcher([]string{
		"!/home/mike/.config/kopia-warm",
		"/home/mike/.config/kopia-warm/cache",
		"!/home/mike/.config/kopia-warm/config",
		"/home/mike/.config",
	})
	for _, p := range []string{
		"/home/mike/.config",
		"/home/mike/.config/kopia-warm",
		"/home/mike/.config/kopia-warm/config",
	} {
		if !m.Excludes(p) {
			t.Errorf("Excludes(%s)=false, want true (parent exclude wins)", p)
		}
	}
}

func TestExplainNegation(t *testing.T) {
	m := NewMatcher([]string{"*.log", "!keep.log"})
	if got := m.Explain("/tmp/a.log"); got != "exclude: *.log" {
		t.Fatalf("a.log: %s", got)
	}
	if got := m.Explain("/tmp/keep.log"); got != "include: !keep.log" {
		t.Fatalf("keep.log: %s", got)
	}
	if got := m.Explain("/tmp/readme"); got != "include" {
		t.Fatalf("readme: %s", got)
	}
}

func TestNegationWorksWithChildGlobs(t *testing.T) {
	// Exclude children of a dir (not the dir itself), then ! carve-outs.
	m := NewMatcher([]string{
		"/home/mike/.config/*",
		"!/home/mike/.config/kopia-warm",
		"/home/mike/.config/kopia-warm/*",
		"!/home/mike/.config/kopia-warm/config",
	})
	cases := map[string]bool{
		"/home/mike/.config":                   false, // parent stays walkable
		"/home/mike/.config/other":             true,
		"/home/mike/.config/kopia-warm":        false,
		"/home/mike/.config/kopia-warm/cache":  true,
		"/home/mike/.config/kopia-warm/config": false,
	}
	for p, want := range cases {
		if got := m.Excludes(p); got != want {
			t.Errorf("Excludes(%s)=%v want %v", p, got, want)
		}
	}
}

func TestInMatchesExcludes(t *testing.T) {
	patterns := []string{"*.tmp", "cache", "a/b", "/a/b", "/a/*/c", "b/*.log", "/x", "c?che", "**/deep", "!keep"}
	dirs := []string{"/", "/a", "/a/b", "/a/z", "/cache", "/x", "/q/a", "/q/cache/y"}
	names := []string{"a", "b", "c", "x", "cache", "keep", "deep", "f.tmp", "f.log"}
	var sets [][]string
	for i, p := range patterns {
		sets = append(sets, []string{p})
		for _, q := range patterns[i+1:] {
			sets = append(sets, []string{p, q})
		}
	}
	for _, set := range sets {
		m := NewMatcher(set)
		for _, d := range dirs {
			in := m.In(d)
			for _, n := range names {
				p := filepath.Join(d, n)
				if got, want := in(n), m.Excludes(p); got != want {
					t.Errorf("%q: In(%q)(%q) = %v, Excludes = %v", set, d, n, got, want)
				}
			}
		}
	}
}
