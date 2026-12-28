package pattern

import (
	"path/filepath"
	"strings"
)

// Matcher evaluates restic-style exclude patterns against absolute paths.
// Logic follows restic 0.20.0 internal/filter (filepath.Match + **, ! negation,
// complete path components, leading / anchors at filesystem root).
type Matcher struct {
	patterns []parsedPattern
}

type parsedPattern struct {
	original string
	parts    []patternPart
	negated  bool
}

type patternPart struct {
	pat      string // "/" for absolute root; "" for **
	isSimple bool
}

// NewMatcher prepares patterns for matching. Empty strings are skipped.
func NewMatcher(patterns []string) *Matcher {
	m := &Matcher{}
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		m.patterns = append(m.patterns, parsePattern(p))
	}
	return m
}

// Empty reports whether no patterns are loaded.
func (m *Matcher) Empty() bool {
	return m == nil || len(m.patterns) == 0
}

// Excludes reports whether path is excluded by the pattern list.
// Negating patterns (!) cancel a prior match; they cannot resurrect
// paths under an excluded directory (caller must not descend, same as restic).
func (m *Matcher) Excludes(path string) bool {
	if m.Empty() {
		return false
	}
	path = filepath.Clean(path)
	strs := splitPath(path)
	matched := false
	hasNeg := false
	for _, p := range m.patterns {
		if p.negated {
			hasNeg = true
			break
		}
	}
	for _, p := range m.patterns {
		ok := matchParts(p.parts, strs)
		if p.negated {
			if ok {
				matched = false
			}
		} else {
			if ok {
				matched = true
				if !hasNeg {
					return true
				}
			}
		}
	}
	return matched
}

// In returns Excludes for the entries of dir, matching each pattern against the
// end of the path only; whatever matches further up is decided once for dir.
func (m *Matcher) In(dir string) func(name string) bool {
	if m.Empty() {
		return func(string) bool { return false }
	}
	for _, p := range m.patterns {
		// ! and ** need the whole path.
		if deep, _ := hasDoubleWildcard(p.parts); deep || p.negated {
			return func(name string) bool { return m.Excludes(filepath.Join(dir, name)) }
		}
	}
	if m.Excludes(dir) {
		return func(string) bool { return true }
	}
	strs := splitPath(filepath.Clean(dir))
	strs = append(strs, "")
	return func(name string) bool {
		strs[len(strs)-1] = name
		for _, p := range m.patterns {
			from := len(strs) - len(p.parts)
			// An absolute pattern only matches from the root.
			if from < 0 || len(p.parts) == 0 || (p.parts[0].pat == "/" && from != 0) {
				continue
			}
			if from == 0 && strs[0] == "/" && p.parts[0].pat != "/" {
				continue
			}
			if matchAt(p.parts, strs[from:]) {
				return true
			}
		}
		return false
	}
}

// matchAt matches parts against the same number of path components.
func matchAt(parts []patternPart, strs []string) bool {
	for i, v := range parts {
		if v.isSimple {
			if v.pat != strs[i] {
				return false
			}
		} else if ok, err := filepath.Match(v.pat, strs[i]); err != nil || !ok {
			return false
		}
	}
	return true
}

// Explain returns a short reason for the final include/exclude decision.
func (m *Matcher) Explain(path string) string {
	if m.Empty() {
		return "include"
	}
	path = filepath.Clean(path)
	if m.Excludes(path) {
		if p := m.MatchingPattern(path); p != "" {
			return "exclude: " + p
		}
		return "exclude"
	}
	if p := m.lastNegation(path); p != "" {
		return "include: " + p
	}
	return "include"
}

func (m *Matcher) lastNegation(path string) string {
	if m.Empty() {
		return ""
	}
	strs := splitPath(filepath.Clean(path))
	var last string
	for _, p := range m.patterns {
		if p.negated && matchParts(p.parts, strs) {
			last = p.original
		}
	}
	return last
}

// MatchingPattern returns the first non-negated pattern that matches path,
// or "" if none. Useful for UI hints. Does not account for later ! cancellation
// in the returned string; use Excludes for the final answer.
func (m *Matcher) MatchingPattern(path string) string {
	if m.Empty() {
		return ""
	}
	if !m.Excludes(path) {
		return ""
	}
	path = filepath.Clean(path)
	strs := splitPath(path)
	var last string
	matched := false
	for _, p := range m.patterns {
		ok := matchParts(p.parts, strs)
		if p.negated {
			if ok {
				matched = false
				last = ""
			}
			continue
		}
		if ok {
			matched = true
			last = p.original
		}
	}
	if matched {
		return last
	}
	return ""
}

func parsePattern(patternStr string) parsedPattern {
	original := patternStr
	negated := false
	if patternStr[0] == '!' {
		negated = true
		patternStr = patternStr[1:]
	}
	// Trailing slash ignored (restic docs).
	patternStr = strings.TrimSuffix(patternStr, "/")
	parts := splitPath(filepath.Clean(patternStr))
	out := make([]patternPart, len(parts))
	for i, part := range parts {
		isSimple := !strings.ContainsAny(part, `\[]*?`)
		if part == "**" {
			part = ""
			isSimple = false
		}
		out[i] = patternPart{part, isSimple}
	}
	return parsedPattern{original, out, negated}
}

func splitPath(p string) []string {
	p = filepath.ToSlash(p)
	parts := strings.Split(p, "/")
	if parts[0] == "" {
		parts[0] = "/"
	}
	// Drop empty segments from trailing slash after Clean.
	filtered := parts[:0]
	for _, part := range parts {
		if part == "" {
			continue
		}
		filtered = append(filtered, part)
	}
	return filtered
}

func hasDoubleWildcard(parts []patternPart) (bool, int) {
	for i, item := range parts {
		if item.pat == "" {
			return true, i
		}
	}
	return false, 0
}

func matchParts(parts []patternPart, strs []string) bool {
	if ok, pos := hasDoubleWildcard(parts); ok {
		for i := 0; i <= len(strs)-len(parts)+1; i++ {
			newPat := make([]patternPart, 0, len(parts)+i)
			newPat = append(newPat, parts[:pos]...)
			for j := 0; j < i; j++ {
				newPat = append(newPat, patternPart{"*", false})
			}
			newPat = append(newPat, parts[pos+1:]...)
			if matchParts(newPat, strs) {
				return true
			}
		}
		return false
	}

	if len(parts) == 0 {
		return len(strs) == 0
	}
	if len(parts) > len(strs) {
		return false
	}

	minOffset := 0
	maxOffset := len(strs) - len(parts)
	if parts[0].pat == "/" {
		maxOffset = 0
	} else if strs[0] == "/" {
		minOffset = 1
	}

	for offset := maxOffset; offset >= minOffset; offset-- {
		ok := true
		for i, v := range parts {
			comp := strs[offset+i]
			var hit bool
			if v.isSimple {
				hit = v.pat == comp
			} else {
				var err error
				hit, err = filepath.Match(v.pat, comp)
				if err != nil {
					hit = false
				}
			}
			if !hit {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}
