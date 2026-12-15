package excludefile

import (
	"path/filepath"
	"sort"
)

// PathSet is the set of absolute exclude paths under the current root
// that sync with tree checkboxes.
type PathSet struct {
	exact map[string]struct{}
	under map[string]struct{} // directories that contain a deeper exact path
}

// NewPathSet builds a set from absolute paths.
func NewPathSet(paths []string) *PathSet {
	ps := &PathSet{
		exact: make(map[string]struct{}),
		under: make(map[string]struct{}),
	}
	for _, p := range paths {
		p = filepath.Clean(p)
		ps.exact[p] = struct{}{}
		for cur := filepath.Dir(p); ; cur = filepath.Dir(cur) {
			ps.under[cur] = struct{}{}
			parent := filepath.Dir(cur)
			if cur == "/" || cur == "." || parent == cur {
				break
			}
		}
	}
	return ps
}

// Exact reports whether path itself is listed.
func (ps *PathSet) Exact(path string) bool {
	if ps == nil {
		return false
	}
	_, ok := ps.exact[filepath.Clean(path)]
	return ok
}

// HasUnder reports whether some listed path is a descendant of path.
func (ps *PathSet) HasUnder(path string) bool {
	if ps == nil {
		return false
	}
	_, ok := ps.under[filepath.Clean(path)]
	return ok
}

// Affects reports exact membership and whether descendants are listed.
func (ps *PathSet) Affects(path string) (exact, pending bool) {
	return ps.Exact(path), ps.HasUnder(path)
}

// All returns sorted exact paths.
func (ps *PathSet) All() []string {
	if ps == nil {
		return nil
	}
	out := make([]string, 0, len(ps.exact))
	for p := range ps.exact {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}
