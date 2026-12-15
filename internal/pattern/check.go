package pattern

import (
	"path/filepath"
)

// CheckResult explains whether a path would be excluded by the matcher,
// walking ancestors the way restic stops descending into excluded dirs.
type CheckResult struct {
	Path     string // path that was asked about
	Excluded bool
	HitPath  string // ancestor (or self) that matched
	Pattern  string // pattern that caused the hit (best-effort)
}

// Check reports whether path is excluded, considering excluded ancestors.
func Check(m *Matcher, path string) CheckResult {
	path = filepath.Clean(path)
	res := CheckResult{Path: path}
	if m == nil || m.Empty() {
		return res
	}
	for _, p := range ancestorChain(path) {
		if m.Excludes(p) {
			res.Excluded = true
			res.HitPath = p
			res.Pattern = m.MatchingPattern(p)
			return res
		}
	}
	return res
}

func ancestorChain(path string) []string {
	path = filepath.Clean(path)
	var chain []string
	for {
		chain = append(chain, path)
		parent := filepath.Dir(path)
		if parent == path {
			break
		}
		path = parent
	}
	// Root-first so we report the highest excluded ancestor (restic stops there).
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain
}
