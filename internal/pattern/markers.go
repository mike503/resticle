package pattern

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// CACHEDIRSignature is the required first-line prefix for a valid CACHEDIR.TAG
// (https://bford.info/cachedir/).
const CACHEDIRSignature = "Signature: 8a477f597d28d172789f06886806bc55"

const cachedirTag = "CACHEDIR.TAG"

// Markers implements restic --exclude-if-present / --exclude-caches semantics
// for local queries (check + TUI). Backup passes the same names to restic.
type Markers struct {
	names  []string
	caches bool
}

// NewMarkers builds a checker. names are --exclude-if-present filenames.
func NewMarkers(names []string, caches bool) *Markers {
	out := make([]string, 0, len(names))
	seen := map[string]bool{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return &Markers{names: out, caches: caches}
}

// DefaultMarkers is .nobackup + CACHEDIR.TAG (exclude-caches).
func DefaultMarkers() *Markers {
	return NewMarkers([]string{".nobackup"}, true)
}

// Empty reports whether no markers are configured.
func (m *Markers) Empty() bool {
	return m == nil || (len(m.names) == 0 && !m.caches)
}

// Detect returns the marker name if dirPath is tagged, else "".
func (m *Markers) Detect(dirPath string) string {
	if m == nil || m.Empty() {
		return ""
	}
	dirPath = filepath.Clean(dirPath)
	for _, name := range m.names {
		if fileExists(filepath.Join(dirPath, name)) {
			return name
		}
	}
	if m.caches && validCacheDirTag(filepath.Join(dirPath, cachedirTag)) {
		return cachedirTag
	}
	return ""
}

// MayTag reports whether a file called name could tag its directory, so a
// directory listing without one needs no Detect.
func (m *Markers) MayTag(name string) bool { return m.isMarkerName(name) }

// Excludes reports whether path is excluded as content of a tagged directory.
// Matches restic: the tagged directory itself and the tag file are not excluded.
func (m *Markers) Excludes(path string) bool {
	return m.MatchingPattern(path) != ""
}

// MatchingPattern returns the marker that excludes path, or "".
func (m *Markers) MatchingPattern(path string) string {
	if m == nil || m.Empty() {
		return ""
	}
	path = filepath.Clean(path)
	base := filepath.Base(path)
	parent := filepath.Dir(path)

	// Tag file itself is kept by restic.
	if m.isMarkerName(base) {
		if m.Detect(parent) == base || (base == cachedirTag && m.caches && validCacheDirTag(path)) {
			return ""
		}
	}

	for dir := parent; ; dir = filepath.Dir(dir) {
		if name := m.Detect(dir); name != "" {
			return name
		}
		next := filepath.Dir(dir)
		if next == dir {
			break
		}
	}
	return ""
}

func (m *Markers) isMarkerName(base string) bool {
	if m == nil {
		return false
	}
	for _, n := range m.names {
		if n == base {
			return true
		}
	}
	return m.caches && base == cachedirTag
}

func fileExists(path string) bool {
	st, err := os.Lstat(path)
	return err == nil && !st.IsDir()
}

func validCacheDirTag(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return false
	}
	return strings.HasPrefix(sc.Text(), CACHEDIRSignature)
}

// Stack combines pattern matching and directory markers for Excluder use.
type Stack struct {
	Patterns *Matcher
	Markers  *Markers
}

// Excludes implements tree.Excluder.
func (s *Stack) Excludes(path string) bool {
	if s == nil {
		return false
	}
	if s.Patterns != nil && s.Patterns.Excludes(path) {
		return true
	}
	return s.Markers != nil && s.Markers.Excludes(path)
}

// MatchingPattern implements tree.Excluder.
func (s *Stack) MatchingPattern(path string) string {
	if s == nil {
		return ""
	}
	if s.Patterns != nil && s.Patterns.Excludes(path) {
		return s.Patterns.MatchingPattern(path)
	}
	if s.Markers != nil {
		return s.Markers.MatchingPattern(path)
	}
	return ""
}

// Explain describes why path is included or excluded.
func (s *Stack) Explain(path string) string {
	if s == nil {
		return "include"
	}
	if s.Excludes(path) {
		if s.Patterns != nil && s.Patterns.Excludes(path) {
			return s.Patterns.Explain(path)
		}
		if s.Markers != nil {
			if p := s.Markers.MatchingPattern(path); p != "" {
				return "exclude: " + p
			}
		}
		return "exclude"
	}
	if s.Patterns != nil {
		return s.Patterns.Explain(path)
	}
	return "include"
}
