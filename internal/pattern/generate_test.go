package pattern

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mike503/resticle/internal/tree"
)

func TestGenerateDenylistMinimal(t *testing.T) {
	dir := t.TempDir()
	mustMkdir(t, filepath.Join(dir, "keep"))
	mustMkdir(t, filepath.Join(dir, "drop"))
	mustMkdir(t, filepath.Join(dir, "mixed", "yes"))
	mustWrite(t, filepath.Join(dir, "keep", "a.txt"), "a")
	mustWrite(t, filepath.Join(dir, "drop", "b.txt"), "b")
	mustWrite(t, filepath.Join(dir, "mixed", "no.txt"), "n")
	mustWrite(t, filepath.Join(dir, "mixed", "yes", "y.txt"), "y")

	root, err := tree.Root(dir, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := root.EnsureChildren(); err != nil {
		t.Fatal(err)
	}

	byName := map[string]*tree.Node{}
	for _, c := range root.Children {
		byName[c.Name] = c
	}

	byName["drop"].SetState(tree.Unchecked)

	mixed := byName["mixed"]
	if err := mixed.EnsureChildren(); err != nil {
		t.Fatal(err)
	}
	for _, c := range mixed.Children {
		if c.Name == "no.txt" {
			c.SetState(tree.Unchecked)
		}
	}

	got := GenerateDenylist(root)
	wantDrop := EscapePath(filepath.Join(dir, "drop"))
	wantNo := EscapePath(filepath.Join(dir, "mixed", "no.txt"))
	if len(got) != 2 {
		t.Fatalf("got %v, want 2 patterns", got)
	}
	if got[0] != wantDrop && got[1] != wantDrop {
		t.Errorf("missing drop exclude: %v", got)
	}
	if got[0] != wantNo && got[1] != wantNo {
		t.Errorf("missing no.txt exclude: %v", got)
	}
	// Fully unchecked dir must be a single pattern, not its children.
	for _, p := range got {
		if filepath.Base(p) == "b.txt" {
			t.Errorf("should not exclude child of unchecked dir: %s", p)
		}
	}
}

func TestGenerateDenylistAllIncluded(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "a"), "a")
	root, err := tree.Root(dir, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = root.EnsureChildren()
	if got := GenerateDenylist(root); len(got) != 0 {
		t.Fatalf("want empty, got %v", got)
	}
}

func TestGenerateDenylistSkipsBaseExcluded(t *testing.T) {
	dir := t.TempDir()
	mustMkdir(t, filepath.Join(dir, "nobackup"))
	mustWrite(t, filepath.Join(dir, "nobackup", "x"), "x")
	mustMkdir(t, filepath.Join(dir, "drop"))
	mustWrite(t, filepath.Join(dir, "drop", "y"), "y")

	m := NewMatcher([]string{"nobackup"})
	root, err := tree.Root(dir, m, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = root.EnsureChildren()
	for _, c := range root.Children {
		if c.Name == "drop" {
			c.SetState(tree.Unchecked)
		}
	}
	got := GenerateDenylist(root)
	if len(got) != 1 || filepath.Base(got[0]) != "drop" {
		t.Fatalf("want only drop, got %v", got)
	}
}

func mustMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
