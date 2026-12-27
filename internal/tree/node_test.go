package tree

import (
	"os"
	"path/filepath"
	"testing"
)

func TestShowSymlinksAsLeaves(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real")
	_ = os.WriteFile(target, []byte("x"), 0o644)
	_ = os.Symlink(target, filepath.Join(dir, "link"))
	_ = os.Mkdir(filepath.Join(dir, "subdir"), 0o755)
	_ = os.Symlink(filepath.Join(dir, "subdir"), filepath.Join(dir, "dirlink"))

	root, err := Root(dir)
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
