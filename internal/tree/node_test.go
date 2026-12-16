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

	root, err := Root(dir, nil, nil)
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

type stubMarkers struct{ name string }

func (s stubMarkers) Detect(dirPath string) string {
	if _, err := os.Lstat(filepath.Join(dirPath, s.name)); err == nil {
		return s.name
	}
	return ""
}

func TestMarkerTagsDirectory(t *testing.T) {
	dir := t.TempDir()
	skip := filepath.Join(dir, "skip")
	_ = os.MkdirAll(filepath.Join(skip, "deep"), 0o755)
	_ = os.WriteFile(filepath.Join(skip, ".nobackup"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(skip, "f"), []byte("x"), 0o644)

	root, err := RootWithMarkers(dir, nil, stubMarkers{name: ".nobackup"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = root.EnsureChildren()
	var skipNode *Node
	for _, c := range root.Children {
		if c.Name == "skip" {
			skipNode = c
		}
	}
	if skipNode == nil || !skipNode.BaseExcluded || skipNode.BasePattern != ".nobackup" {
		t.Fatalf("skip want marker-excluded, got %+v", skipNode)
	}
	_ = skipNode.EnsureChildren()
	for _, c := range skipNode.Children {
		if !c.BaseExcluded {
			t.Fatalf("child %s should inherit base exclude", c.Name)
		}
	}
}

func TestShowSymlinksAsLeaves(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real")
	_ = os.WriteFile(target, []byte("x"), 0o644)
	_ = os.Symlink(target, filepath.Join(dir, "link"))
	_ = os.Mkdir(filepath.Join(dir, "subdir"), 0o755)
	_ = os.Symlink(filepath.Join(dir, "subdir"), filepath.Join(dir, "dirlink"))

	root, err := Root(dir, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = root.EnsureChildren()
	var link, dirlink *Node
	for _, c := range root.Children {
		switch c.Name {
		case "link":
			link = c
		case "dirlink":
			dirlink = c
		}
	}
	if link == nil || !link.IsSymlink || link.IsDir {
		t.Fatalf("file symlink want leaf, got %+v", link)
	}
	if link.LinkTarget != target {
		t.Fatalf("link target=%q want %q", link.LinkTarget, target)
	}
	if dirlink == nil || !dirlink.IsSymlink || dirlink.IsDir {
		t.Fatalf("dir symlink must not be enterable, got %+v", dirlink)
	}
}

func TestBaseExcludeAppliesEverywhere(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "a", "nobackup", "deep"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "a", "nobackup", "deep", "f"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("k"), 0o644)

	ex := stubExcluder{pat: "nobackup"}
	root, err := Root(dir, ex, nil)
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
	_ = a.EnsureChildren()
	var nb *Node
	for _, c := range a.Children {
		if c.Name == "nobackup" {
			nb = c
		}
	}
	if nb == nil || !nb.BaseExcluded || nb.State != Unchecked {
		t.Fatalf("nobackup should be base-excluded, got %+v", nb)
	}
	nb.Toggle()
	if nb.State != Unchecked {
		t.Fatal("base-excluded must not toggle to included")
	}
	_ = nb.EnsureChildren()
	if len(nb.Children) == 0 || !nb.Children[0].BaseExcluded {
		t.Fatal("children under base-excluded dir should inherit")
	}
}

type stubExcluder struct{ pat string }

func (s stubExcluder) Excludes(path string) bool {
	return filepath.Base(path) == s.pat || pathContainsComponent(path, s.pat)
}

func (s stubExcluder) MatchingPattern(path string) string {
	if s.Excludes(path) {
		return s.pat
	}
	return ""
}

func pathContainsComponent(path, name string) bool {
	for path != "/" && path != "." && path != "" {
		if filepath.Base(path) == name {
			return true
		}
		parent := filepath.Dir(path)
		if parent == path {
			break
		}
		path = parent
	}
	return false
}
