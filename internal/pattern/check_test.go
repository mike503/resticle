package pattern

import (
	"os"
	"path/filepath"
	"testing"
)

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
	r := Check(NewMatcher([]string{}), "/home/mike/x")
	if r.Excluded {
		t.Fatal("empty patterns => included")
	}
}

func TestCheckMarkers(t *testing.T) {
	dir := t.TempDir()
	skip := filepath.Join(dir, "skip")
	_ = os.MkdirAll(skip, 0o755)
	_ = os.WriteFile(filepath.Join(skip, ".nobackup"), []byte(""), 0o644)
	_ = os.WriteFile(filepath.Join(skip, "f"), []byte("x"), 0o644)

	stack := &Stack{
		Patterns: NewMatcher(nil),
		Markers:  NewMarkers([]string{".nobackup"}, false),
	}
	if Check(stack, skip).Excluded {
		t.Fatal("tagged dir itself not excluded by restic semantics")
	}
	r := Check(stack, filepath.Join(skip, "f"))
	if !r.Excluded || r.Pattern != ".nobackup" {
		t.Fatalf("content want excluded by .nobackup, got %+v", r)
	}
}
