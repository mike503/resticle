package pattern

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mike503/resticle/internal/tree"
)

// GenerateDenylist walks a selection tree and produces a minimal, sorted,
// de-duplicated list of anchored restic exclude patterns.
//
// Rules (from the design):
//   - A fully unchecked directory becomes one anchored full-path exclude.
//   - A partial directory gets an explicit exclude for each unchecked child,
//     then recurses into partial children.
//   - Never exclude a directory that has any selected descendant.
//   - Checked subtrees emit nothing.
func GenerateDenylist(root *tree.Node) []string {
	if root == nil {
		return nil
	}
	var out []string
	collectDenylist(root, &out)
	out = uniqueSorted(out)
	return out
}

func collectDenylist(n *tree.Node, out *[]string) {
	switch n.State {
	case tree.Checked:
		return
	case tree.Unchecked:
		*out = append(*out, anchored(n.Path))
		return
	case tree.Partial:
		// Need children to expand partials. If not loaded, treat as checked
		// (fail toward backup — we cannot invent excludes for unknown kids).
		if err := n.EnsureChildren(); err != nil || len(n.Children) == 0 {
			return
		}
		for _, c := range n.Children {
			switch c.State {
			case tree.Unchecked:
				*out = append(*out, anchored(c.Path))
			case tree.Partial:
				collectDenylist(c, out)
			case tree.Checked:
				// nothing
			}
		}
	}
}

func anchored(path string) string {
	p := EscapePath(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}

func uniqueSorted(in []string) []string {
	if len(in) == 0 {
		return in
	}
	sort.Strings(in)
	out := in[:0]
	var prev string
	for i, s := range in {
		if i == 0 || s != prev {
			out = append(out, s)
			prev = s
		}
	}
	return out
}

// FormatExcludeFile renders patterns as an exclude-file body (one per line).
// No header comment — restic comment syntax is not assumed until verified.
func FormatExcludeFile(patterns []string) string {
	if len(patterns) == 0 {
		return ""
	}
	return strings.Join(patterns, "\n") + "\n"
}

// WriteSummary returns a short human description of what will be written.
func WriteSummary(patterns []string) string {
	switch len(patterns) {
	case 0:
		return "no excludes (everything under the root is included)"
	case 1:
		return "1 exclude pattern"
	default:
		return fmt.Sprintf("%d exclude patterns", len(patterns))
	}
}
