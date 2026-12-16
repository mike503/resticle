package tree

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Excluder decides whether a path is excluded by base/global patterns.
type Excluder interface {
	Excludes(path string) bool
	MatchingPattern(path string) string
}

// MarkerDetector tags directories that contain --exclude-if-present / CACHEDIR.TAG
// markers. The tagged directory is shown as base-excluded in the TUI so it
// cannot be re-included without removing the marker file.
type MarkerDetector interface {
	Detect(dirPath string) string
}

// PathBook marks absolute paths from the exclude file that sync with checkboxes.
type PathBook interface {
	Exact(path string) bool
	HasUnder(path string) bool
}

// Node is one filesystem entry in the selection tree.
// Children are loaded lazily via EnsureChildren.
type Node struct {
	Name       string
	Path       string
	IsDir      bool
	IsSymlink  bool   // shown as a leaf; never followed (matches restic)
	LinkTarget string // symlink text when IsSymlink
	Size       int64  // for files: size; for dirs: sum of loaded children (approx until fully walked)
	State      State
	Parent     *Node
	Children   []*Node

	// BaseExcluded is true when a base exclude pattern matched this path
	// (or an ancestor). These nodes start unchecked and cannot be re-included
	// from the TUI without editing the base exclude file (or a future ! line).
	BaseExcluded bool
	// BasePattern is the pattern that caused BaseExcluded (hint for UI).
	BasePattern string
	// Explicit is true when the user directly set this node's state (toggle).
	// Parents that only became Unchecked via bubbling are not Explicit, so
	// denylist generation expands them instead of excluding the whole dir.
	Explicit bool

	// childrenLoaded is true once we have attempted to read the directory.
	childrenLoaded bool
	// loadErr is set when reading the directory failed (permission, etc.).
	loadErr error
	// sizeExact is true when Size reflects a full recursive walk of this subtree.
	sizeExact bool

	excluder Excluder
	markers  MarkerDetector
	paths    PathBook
}

// Root creates a checked root node for an absolute path.
func Root(absPath string, ex Excluder, paths PathBook) (*Node, error) {
	return RootWithMarkers(absPath, ex, nil, paths)
}

// RootWithMarkers is Root plus directory marker detection (exclude-if-present).
func RootWithMarkers(absPath string, ex Excluder, markers MarkerDetector, paths PathBook) (*Node, error) {
	absPath = filepath.Clean(absPath)
	info, err := os.Lstat(absPath)
	if err != nil {
		return nil, err
	}
	n := &Node{
		Name:     filepath.Base(absPath),
		Path:     absPath,
		IsDir:    info.IsDir(),
		State:    Checked,
		excluder: ex,
		markers:  markers,
		paths:    paths,
	}
	if absPath == "/" {
		n.Name = "/"
	}
	if !info.IsDir() {
		n.Size = info.Size()
		n.sizeExact = true
	}
	n.applyBaseExclude()
	n.applyMarkerExclude()
	n.applyPathBook()
	return n, nil
}

func (n *Node) applyBaseExclude() {
	if n.Parent != nil && n.Parent.BaseExcluded {
		n.BaseExcluded = true
		n.BasePattern = n.Parent.BasePattern
		n.State = Unchecked
		return
	}
	if n.excluder == nil || !n.excluder.Excludes(n.Path) {
		return
	}
	n.BaseExcluded = true
	n.BasePattern = n.excluder.MatchingPattern(n.Path)
	n.State = Unchecked
}

func (n *Node) applyMarkerExclude() {
	if n.BaseExcluded || !n.IsDir || n.markers == nil {
		return
	}
	if name := n.markers.Detect(n.Path); name != "" {
		n.BaseExcluded = true
		n.BasePattern = name
		n.State = Unchecked
	}
}

func (n *Node) applyPathBook() {
	if n.BaseExcluded || n.paths == nil {
		return
	}
	if n.paths.Exact(n.Path) {
		n.State = Unchecked
		n.Explicit = true
		return
	}
	if n.IsDir && n.paths.HasUnder(n.Path) {
		n.State = Partial
		n.Explicit = false
	}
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
			Name:     e.Name(),
			Path:     filepath.Join(n.Path, e.Name()),
			IsDir:    e.IsDir(),
			State:    inheritState(n.State),
			Parent:   n,
			excluder: n.excluder,
			markers:  n.markers,
			paths:    n.paths,
		}
		// Symlinks are leaves (restic archives the link, does not follow).
		if info.Mode()&os.ModeSymlink != 0 {
			child.IsSymlink = true
			child.IsDir = false
			child.Size = info.Size() // length of link path text
			child.sizeExact = true
			if tgt, err := os.Readlink(child.Path); err == nil {
				child.LinkTarget = tgt
			}
		} else if !e.IsDir() {
			child.Size = info.Size()
			child.sizeExact = true
		}
		child.applyBaseExclude()
		child.applyMarkerExclude()
		if !child.BaseExcluded {
			// Path-book overrides inherit when this path (or a descendant) is listed.
			child.applyPathBook()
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
	n.recomputeStateFromChildren()
	n.bubbleUp()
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
// Base-excluded nodes cannot be toggled to included.
func (n *Node) Toggle() {
	if n == nil {
		return
	}
	if n.BaseExcluded {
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
// Base-excluded nodes stay unchecked.
func (n *Node) SetState(s State) {
	if n == nil || s == Partial {
		return
	}
	if n.BaseExcluded {
		s = Unchecked
	}
	n.Explicit = !n.BaseExcluded
	n.setRecursive(s, true)
	n.bubbleUp()
}

func (n *Node) setRecursive(s State, rootOfSet bool) {
	if n.BaseExcluded {
		n.State = Unchecked
		n.Explicit = false
	} else {
		n.State = s
		if !rootOfSet {
			n.Explicit = false
		}
	}
	if !n.childrenLoaded {
		return
	}
	for _, c := range n.Children {
		c.setRecursive(s, false)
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
	if n.BaseExcluded {
		n.State = Unchecked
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
		n.Explicit = false
	case sawChecked && !sawUnchecked:
		n.State = Checked
		n.Explicit = false
	case sawUnchecked && !sawChecked:
		n.State = Unchecked
		// Bubbled full-exclude is not an explicit user choice on this node.
		n.Explicit = false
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
