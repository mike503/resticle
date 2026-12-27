package tree

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Node is one filesystem entry. Children are loaded lazily via EnsureChildren.
// Whether a node is backed up is decided by package selection, not stored here.
type Node struct {
	Name       string
	Path       string
	IsDir      bool
	IsSymlink  bool   // shown as a leaf; never followed (matches restic)
	LinkTarget string // symlink text when IsSymlink
	Size       int64  // for files: size; for dirs: sum of loaded children (approx until fully walked)
	Parent     *Node
	Children   []*Node

	// childrenLoaded is true once we have attempted to read the directory.
	childrenLoaded bool
	// loadErr is set when reading the directory failed (permission, etc.).
	loadErr error
}

// Root creates the root node for an absolute path.
func Root(absPath string) (*Node, error) {
	absPath = filepath.Clean(absPath)
	info, err := os.Lstat(absPath)
	if err != nil {
		return nil, err
	}
	n := &Node{Name: filepath.Base(absPath), Path: absPath, IsDir: info.IsDir()}
	if absPath == "/" {
		n.Name = "/"
	}
	if !info.IsDir() {
		n.Size = info.Size()
	}
	return n, nil
}

// EnsureChildren loads direct children if this is a directory and not yet loaded.
// Does not follow symlinks. Permission errors are recorded, not fatal.
func (n *Node) EnsureChildren() error {
	if n == nil || !n.IsDir || n.childrenLoaded {
		return n.loadErr
	}
	n.childrenLoaded = true

	entries, err := os.ReadDir(n.Path)
	if err != nil {
		n.loadErr = err
		return err
	}

	children := make([]*Node, 0, len(entries))
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		child := &Node{
			Name:   e.Name(),
			Path:   filepath.Join(n.Path, e.Name()),
			IsDir:  e.IsDir(),
			Parent: n,
		}
		// Symlinks are leaves (restic archives the link, does not follow).
		if info.Mode()&os.ModeSymlink != 0 {
			child.IsSymlink = true
			child.IsDir = false
			child.Size = info.Size() // length of link path text
			if tgt, err := os.Readlink(child.Path); err == nil {
				child.LinkTarget = tgt
			}
		} else if !e.IsDir() {
			child.Size = info.Size()
		}
		children = append(children, child)
	}
	sort.Slice(children, func(i, j int) bool {
		if children[i].IsDir != children[j].IsDir {
			return children[i].IsDir // directories first
		}
		return strings.ToLower(children[i].Name) < strings.ToLower(children[j].Name)
	})
	n.Children = children
	for p := n; p != nil && len(children) > 0; p = p.Parent {
		var sum int64
		for _, c := range p.Children {
			sum += c.Size
		}
		p.Size = sum
	}
	return nil
}

// VisibleChildren returns children for display (already sorted).
func (n *Node) VisibleChildren() []*Node {
	if n == nil {
		return nil
	}
	_ = n.EnsureChildren()
	return n.Children
}

// Depth returns how many parents this node has.
func (n *Node) Depth() int {
	d := 0
	for p := n.Parent; p != nil; p = p.Parent {
		d++
	}
	return d
}

// LoadErr returns any error from loading this directory.
func (n *Node) LoadErr() error {
	if n == nil {
		return nil
	}
	return n.loadErr
}

// ChildrenLoaded reports whether EnsureChildren has been called.
func (n *Node) ChildrenLoaded() bool {
	return n != nil && n.childrenLoaded
}
