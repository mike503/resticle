package pattern

import "testing"

func TestCheckAncestorStopsDescent(t *testing.T) {
	m := NewMatcher([]string{"/home/mike/.config"})
	r := Check(m, "/home/mike/.config/kopia-warm/config/x")
	if !r.Excluded {
		t.Fatal("want excluded")
	}
	if r.HitPath != "/home/mike/.config" {
		t.Fatalf("HitPath=%q", r.HitPath)
	}
}

func TestCheckChildGlobCarveOut(t *testing.T) {
	m := NewMatcher([]string{
		"/home/mike/.config/*",
		"!/home/mike/.config/kopia-warm",
		"/home/mike/.config/kopia-warm/*",
		"!/home/mike/.config/kopia-warm/config",
	})
	if Check(m, "/home/mike/.config/kopia-warm/config/c.yml").Excluded {
		t.Fatal("config tree should be included")
	}
	if !Check(m, "/home/mike/.config/kopia-warm/cache/x").Excluded {
		t.Fatal("cache should be excluded")
	}
	if !Check(m, "/home/mike/.config/other/y").Excluded {
		t.Fatal("other should be excluded")
	}
}

func TestCheckEmptyIncluded(t *testing.T) {
	r := Check(NewMatcher(nil), "/home/mike/x")
	if r.Excluded {
		t.Fatal("empty patterns => included")
	}
}
