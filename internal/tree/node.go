package tree

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Node is one filesystem entry in the selection tree.
// Children are loaded lazily via EnsureChildren.
type Node struct {
	Name     string
	Path     string
	IsDir    bool
	Size     int64 // for files: size; for dirs: sum of loaded children (approx until fully walked)
	State    State
	Parent   *Node
	Children []*Node

	// childrenLoaded is true once we have attempted to read the directory.
	childrenLoaded bool
	// loadErr is set when reading the directory failed (permission, etc.).
	loadErr error
	// sizeExact is true when Size reflects a full recursive walk of this subtree.
	sizeExact bool
}

// Root creates a checked root node for an absolute path.
func Root(absPath string) (*Node, error) {
	absPath = filepath.Clean(absPath)
	info, err := os.Lstat(absPath)
	if err != nil {
		return nil, err
	}
	n := &Node{
		Name:  filepath.Base(absPath),
		Path:  absPath,
		IsDir: info.IsDir(),
		State: Checked,
	}
	if absPath == "/" {
		n.Name = "/"
	}
	if !info.IsDir() {
		n.Size = info.Size()
		n.sizeExact = true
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
		// Skip symlinks entirely for size/walk safety (restic may still follow
		// depending on flags; explorer stays out of loops).
		if info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		child := &Node{
			Name:   e.Name(),
			Path:   filepath.Join(n.Path, e.Name()),
			IsDir:  e.IsDir(),
			State:  inheritState(n.State),
			Parent: n,
		}
		if !e.IsDir() {
			child.Size = info.Size()
			child.sizeExact = true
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
	n.recomputeSizeFromChildren()
	return nil
}

func inheritState(parent State) State {
	if parent == Unchecked {
		return Unchecked
	}
	// Checked and Partial both mean "new child defaults to included"
	// (fail toward backing up). Partial only exists after mixed toggles;
	// newly discovered children under Partial are included.
	return Checked
}

// Toggle flips this node's selection and propagates to descendants and ancestors.
// Checked/Partial → Unchecked; Unchecked → Checked.
func (n *Node) Toggle() {
	if n == nil {
		return
	}
	switch n.State {
	case Unchecked:
		n.SetState(Checked)
	default:
		n.SetState(Unchecked)
	}
}

// SetState sets this node (and loaded descendants) to Checked or Unchecked,
// then recomputes ancestors. Partial is not a valid target.
func (n *Node) SetState(s State) {
	if n == nil || s == Partial {
		return
	}
	n.setRecursive(s)
	n.bubbleUp()
}

func (n *Node) setRecursive(s State) {
	n.State = s
	if !n.childrenLoaded {
		return
	}
	for _, c := range n.Children {
		c.setRecursive(s)
	}
}

func (n *Node) bubbleUp() {
	for p := n.Parent; p != nil; p = p.Parent {
		p.recomputeStateFromChildren()
	}
}

func (n *Node) recomputeStateFromChildren() {
	if !n.childrenLoaded || len(n.Children) == 0 {
		return
	}
	var sawChecked, sawUnchecked, sawPartial bool
	for _, c := range n.Children {
		switch c.State {
		case Checked:
			sawChecked = true
		case Unchecked:
			sawUnchecked = true
		case Partial:
			sawPartial = true
		}
	}
	switch {
	case sawPartial || (sawChecked && sawUnchecked):
		n.State = Partial
	case sawChecked && !sawUnchecked:
		n.State = Checked
	case sawUnchecked && !sawChecked:
		n.State = Unchecked
	}
}

func (n *Node) recomputeSizeFromChildren() {
	if !n.IsDir {
		return
	}
	var sum int64
	exact := n.childrenLoaded
	for _, c := range n.Children {
		sum += c.Size
		if !c.sizeExact {
			exact = false
		}
	}
	n.Size = sum
	n.sizeExact = exact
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
