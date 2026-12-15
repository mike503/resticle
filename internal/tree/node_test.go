package tree

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTogglePropagatesAndBubbles(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "a", "b"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "a", "b", "f"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "a", "keep.txt"), []byte("k"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "c"), []byte("y"), 0o644)

	root, err := Root(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = root.EnsureChildren()
	var a *Node
	for _, c := range root.Children {
		if c.Name == "a" {
			a = c
		}
	}
	if a == nil {
		t.Fatal("missing a")
	}
	_ = a.EnsureChildren()
	var b *Node
	for _, c := range a.Children {
		if c.Name == "b" {
			b = c
		}
	}
	_ = b.EnsureChildren()

	b.SetState(Unchecked)
	if a.State != Partial {
		t.Fatalf("a want partial (b out, keep.txt in), got %s", a.State)
	}
	if root.State != Partial {
		t.Fatalf("root want partial, got %s", root.State)
	}

	a.SetState(Unchecked)
	if a.State != Unchecked {
		t.Fatal("a should be unchecked")
	}
	if b.State != Unchecked {
		t.Fatal("b should inherit unchecked")
	}
	// sibling c still checked → root partial
	if root.State != Partial {
		t.Fatalf("root want partial after excluding a, got %s", root.State)
	}

	root.SetState(Checked)
	if a.State != Checked || b.State != Checked {
		t.Fatal("set root checked should cascade")
	}
}

func TestSkipSymlinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real")
	_ = os.WriteFile(target, []byte("x"), 0o644)
	_ = os.Symlink(target, filepath.Join(dir, "link"))

	root, err := Root(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = root.EnsureChildren()
	for _, c := range root.Children {
		if c.Name == "link" {
			t.Fatal("symlink should be skipped")
		}
	}
}
