package selection

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/mike503/resticle/internal/excludefile"
	"github.com/mike503/resticle/internal/includefile"
	"github.com/mike503/resticle/internal/pattern"
)

// Options builds a Selection.
type Options struct {
	Root      string           // only literal lines at or under Root are edited
	Excludes  *excludefile.Doc // may be nil
	Includes  *includefile.Doc // non-nil selects include mode
	Markers   *pattern.Markers
	Sources   []string // exclude mode, for --one-file-system
	ExtraArgs []string // backup.extra_args
}

// Selection is the editable state behind the tree. It is not safe for
// concurrent use, except for the scans returned by Scan.
type Selection struct {
	opt Options

	globs    []string // exclude patterns that are not editable paths
	globbed  *pattern.Matcher
	negated  bool            // the exclude file has ! lines
	original []string        // exclude patterns in file order
	exclude  map[string]bool // editable literal excludes

	include map[string]bool   // editable literal includes
	fixed   map[string]string // wildcard or out-of-root matches -> line

	excludeDirty  bool            // exclude set has differed from the file since New
	savedExclude  map[string]bool // as last read or written
	savedInclude  map[string]bool
	wroteExcludes bool
	opaque        bool // extra_args exclude things we cannot evaluate
	r             *rules
}

// State is how a path is shown.
type State struct {
	Coverage Coverage
	Locked   bool // excluded in a way the tree cannot undo
}

// New loads the editable state from the documents.
func New(opt Options) *Selection {
	opt.Root = filepath.Clean(opt.Root)
	if opt.Markers == nil {
		opt.Markers = pattern.DefaultMarkers()
	}
	s := &Selection{opt: opt, exclude: map[string]bool{}, include: map[string]bool{}, fixed: map[string]string{}}
	if opt.Excludes != nil {
		for _, line := range opt.Excludes.Patterns() {
			s.original = append(s.original, line)
			if excludefile.IsSyncPath(line, opt.Root) {
				p, _ := pattern.UnescapeLine(line)
				s.exclude[filepath.Clean(p)] = true
			} else {
				s.globs = append(s.globs, line)
			}
		}
	}
	s.globbed = pattern.NewMatcher(s.globs)
	s.negated = slices.ContainsFunc(s.original, func(p string) bool { return strings.HasPrefix(p, "!") })
	if opt.Includes != nil {
		for _, e := range opt.Includes.Entries() {
			if e.Literal != "" && s.Manages(e.Literal) {
				s.include[e.Literal] = true
			}
		}
	}
	s.expand()
	for _, a := range opt.ExtraArgs {
		if strings.HasPrefix(a, "--exclude") || strings.HasPrefix(a, "--iexclude") || strings.HasPrefix(a, "-e") {
			s.opaque = true
		}
	}
	s.savedExclude, s.savedInclude = maps.Clone(s.exclude), maps.Clone(s.include)
	s.rebuild("")
	return s
}

// expand matches the include lines that are not editable here against the disk.
func (s *Selection) expand() {
	s.fixed = map[string]string{}
	if s.opt.Includes == nil {
		return
	}
	for _, e := range s.opt.Includes.Entries() {
		if e.Literal != "" && s.Manages(e.Literal) {
			continue
		}
		for _, p := range e.Matches() {
			s.fixed[p] = e.Line
		}
	}
}

// Refresh forgets what was read from disk for path, everything in it and the
// folders above, so they are scanned afresh. Ticks, saved or not, are kept.
func (s *Selection) Refresh(path string) {
	s.expand()
	s.rebuild(path)
}

// IncludeMode reports whether an include file drives the selection.
func (s *Selection) IncludeMode() bool { return s.opt.Includes != nil }

// Manages reports whether a literal line for path is editable here.
func (s *Selection) Manages(path string) bool { return within(path, s.opt.Root) }

// rebuild snapshots the rules, keeping scan results unrelated to changed.
func (s *Selection) rebuild(changed string) {
	patterns := s.original
	if s.excludeDirty {
		lines := slices.Clone(s.globs)
		for p := range s.exclude {
			lines = append(lines, pattern.EscapeLine(p))
		}
		patterns = excludefile.OrderLines(lines)
	}
	r := &rules{
		verdicts: map[string]verdict{},
		blocked:  map[string]string{},
		include:  s.IncludeMode(),
		matcher:  pattern.NewMatcher(patterns),
		markers:  s.opt.Markers,
		targets:  map[string]string{},
		below:    map[string]bool{},
		oneFS:    slices.Contains(s.opt.ExtraArgs, "--one-file-system") || slices.Contains(s.opt.ExtraArgs, "-x"),
		mounts:   map[string]bool{},
		cache:    map[string]entry{},
	}
	for _, p := range s.opt.Sources {
		r.mounts[p] = true
	}
	maps.Copy(r.targets, s.fixed)
	for p := range s.include {
		if _, err := os.Lstat(p); err == nil {
			r.targets[p] = pattern.EscapeLine(p)
		}
	}
	for p := range r.targets {
		for d := filepath.Dir(p); !r.below[d]; d = filepath.Dir(d) {
			r.below[d] = true
		}
	}
	if old := s.r; old != nil && !s.negated {
		old.mu.Lock()
		for p, e := range old.cache {
			if e.done && !related(p, changed) {
				r.cache[p] = e
			}
		}
		old.mu.Unlock()
	}
	s.r = r
}

// State returns what is known now, without scanning.
func (s *Selection) State(path string, isDir bool) State {
	v := s.r.eval(path)
	below := isDir && s.r.below[path]
	// A directory matched by a pattern stays filtered even if it were listed.
	locked := v.why != "" && s.lockedAt(path) ||
		s.IncludeMode() && !v.covered && isDir && s.filtered(path) != ""

	var c Coverage
	switch {
	case !v.admitted && !below:
		return State{Coverage: None, Locked: locked}
	case !isDir:
		c = Full
	default:
		if v.admitted && !below && s.r.blocks(path) != "" {
			return State{Coverage: None, Locked: true}
		}
		c = s.r.cached(path).cov
	}
	if (c == Full || c == Partial) && s.opaque {
		c = Unknown
	}
	return State{Coverage: c}
}

// filtered says what would empty an unlisted directory even if it were listed:
// a pattern or marker. A literal exclude does not count, ticking removes it.
func (s *Selection) filtered(path string) string {
	if s.globbed.Excludes(path) {
		return s.globbed.MatchingPattern(path)
	}
	return s.r.markers.Detect(path)
}

// Size is the size of what is backed up in a directory, if the scan has got
// that far. atLeast means something in it could not be read.
func (s *Selection) Size(path string) (bytes int64, atLeast, ok bool) {
	if s.opaque {
		return 0, false, false
	}
	if !s.r.eval(path).admitted && !s.r.below[path] {
		return 0, false, true
	}
	e := s.r.cached(path)
	return e.bytes, e.short, e.done
}

// lockedAt reports whether an excluded path cannot be re-included by editing
// literal lines: a glob, marker or out-of-root line is responsible.
func (s *Selection) lockedAt(path string) bool {
	for p := path; filepath.Dir(p) != p; p = filepath.Dir(p) {
		if s.r.targets[p] != "" {
			break // excludes above a target do not apply
		}
		if s.globbed.Excludes(p) || s.r.blocks(filepath.Dir(p)) != "" {
			return true
		}
	}
	return false
}

// Scan returns a function that determines a directory's coverage. It may run in
// another goroutine; set stop to abandon it. seen counts entries examined.
func (s *Selection) Scan(path string) func(stop *atomic.Bool, seen *atomic.Int64) {
	r := s.r
	v := r.eval(path)
	return func(stop *atomic.Bool, seen *atomic.Int64) { r.scan(path, v.admitted, stop, seen, nil) }
}

// NeedsScan reports whether scanning path could tell us more.
func (s *Selection) NeedsScan(path string) bool {
	if s.r.cached(path).done {
		return false
	}
	v := s.r.eval(path)
	if !v.admitted && !s.r.below[path] {
		return false
	}
	return !(v.admitted && !s.r.below[path] && s.r.blocks(path) != "")
}

// Explain says why path is or is not backed up.
func (s *Selection) Explain(path string) string {
	v := s.r.eval(path)
	switch {
	case v.admitted && v.line != "":
		if s.r.targets[path] != "" && s.r.matcher.Excludes(path) {
			return "include: " + v.line + " (listed, so excludes do not apply to it)"
		}
		return "include: " + v.line
	case v.admitted:
		return "include"
	case v.why != "":
		return "exclude: " + v.why
	case s.r.below[path]:
		return "not included (some items inside are)"
	default:
		return "not included"
	}
}

// Included reports whether restic would back up path.
func (s *Selection) Included(path string) bool { return s.r.eval(path).admitted }

// Toggle ticks or unticks path according to what is shown. The returned note
// describes anything left over.
func (s *Selection) Toggle(path string, isDir bool) (string, error) {
	st := s.State(path, isDir)
	// "Nothing" with no literal exclude to lift (say, every file matches a glob)
	// can only be unticked. A locked path that is listed can still be unlisted.
	nothing := st.Coverage == None && !st.Locked && s.r.eval(path).admitted && !s.excludesUnder(path)
	if nothing || st.Locked && s.include[path] {
		return s.Untick(path)
	}
	if st.Coverage == None || !s.r.eval(path).covered {
		return s.Tick(path, isDir)
	}
	return s.Untick(path)
}

func (s *Selection) excludesUnder(path string) bool {
	for p := range s.exclude {
		if within(p, path) {
			return true
		}
	}
	return false
}

// Tick selects path and everything in it.
func (s *Selection) Tick(path string, isDir bool) (string, error) {
	if s.State(path, isDir).Locked {
		why := s.Explain(path)
		if by := s.filtered(path); by != "" && !s.r.eval(path).covered {
			why = "exclude: " + by
		}
		return "", fmt.Errorf("locked: %s", why)
	}
	exclude, include := maps.Clone(s.exclude), maps.Clone(s.include)
	top, stale := path, ""
	if s.IncludeMode() && !s.r.eval(path).covered {
		// Nothing above is listed, so literal excludes up there filter nothing
		// wanted. Drop them; excluding their other contents would be noise.
		for p := filepath.Dir(path); s.Manages(p) && filepath.Dir(p) != p; p = filepath.Dir(p) {
			if s.exclude[p] {
				delete(s.exclude, p)
				top, stale = p, "removed the old exclude on "+p
			}
		}
		maps.DeleteFunc(s.exclude, func(p string, _ bool) bool { return within(p, path) })
	} else {
		var err error
		if top, err = s.unexclude(path); err != nil {
			s.exclude = exclude
			return "", err
		}
	}
	s.commit(exclude, include, top)
	if s.IncludeMode() && !s.r.eval(path).covered {
		s.include[path] = true
		// Lines below are now redundant, unless they override an exclude.
		for p := range s.include {
			if p != path && within(p, path) && !s.r.matcher.Excludes(p) {
				delete(s.include, p)
			}
		}
	}
	s.commit(exclude, include, top)
	if v := s.r.eval(path); !v.admitted {
		return "still " + s.Explain(path), nil
	}
	return stale, nil
}

// Untick deselects path.
func (s *Selection) Untick(path string) (string, error) {
	if line := s.fixed[path]; line != "" {
		return "", fmt.Errorf("selected by %q; edit the include file", line)
	}
	exclude, include := maps.Clone(s.exclude), maps.Clone(s.include)
	under := func(p string, _ bool) bool { return within(p, path) }
	if s.IncludeMode() {
		maps.DeleteFunc(s.include, under)
		s.commit(exclude, include, path)
	}
	// Still selected by something above (always so in exclude mode): exclude it,
	// which leaves files added to the parent later selected.
	if s.r.eval(path).covered {
		maps.DeleteFunc(s.exclude, under)
		s.exclude[path] = true
		s.commit(exclude, include, path)
		if s.r.eval(path).admitted {
			return "still " + s.Explain(path), nil
		}
	}
	for p, line := range s.fixed {
		if within(p, path) {
			return fmt.Sprintf("items inside are still selected by %q", line), nil
		}
	}
	return "", nil
}

// unexclude removes literal excludes at and under path. An excluded ancestor is
// replaced by excludes for everything beside the route down to path.
func (s *Selection) unexclude(path string) (top string, err error) {
	top = path
	var above []string
	for p := filepath.Dir(path); s.Manages(p); p = filepath.Dir(p) {
		above = append(above, p)
		if filepath.Dir(p) == p {
			break
		}
	}
	expanding := false
	for i := len(above) - 1; i >= 0; i-- {
		dir := above[i]
		if s.exclude[dir] {
			delete(s.exclude, dir)
			if !expanding {
				expanding, top = true, dir
			}
		}
		if !expanding {
			continue
		}
		next := path
		if i > 0 {
			next = above[i-1]
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return "", err
		}
		for _, e := range entries {
			if p := filepath.Join(dir, e.Name()); p != next {
				s.exclude[p] = true
			}
		}
	}
	maps.DeleteFunc(s.exclude, func(p string, _ bool) bool { return within(p, path) })
	return top, nil
}

func (s *Selection) commit(exclude, include map[string]bool, changed string) {
	s.excludeDirty = s.excludeDirty || !maps.Equal(exclude, s.exclude)
	s.rebuild(changed)
}

// Unsaved reports whether the ticks differ from what is on disk.
func (s *Selection) Unsaved() bool {
	return !maps.Equal(s.exclude, s.savedExclude) || s.IncludeMode() && !maps.Equal(s.include, s.savedInclude)
}

// Save writes the files that changed and returns their paths. In exclude mode
// the first save always rewrites the exclude file.
func (s *Selection) Save() ([]string, error) {
	var wrote []string
	if s.IncludeMode() && !maps.Equal(s.include, s.savedInclude) {
		if err := s.opt.Includes.Save(s.Manages, s.include); err != nil {
			return wrote, err
		}
		s.savedInclude = maps.Clone(s.include)
		wrote = append(wrote, s.opt.Includes.Path)
	}
	first := !s.IncludeMode() && !s.wroteExcludes
	if s.opt.Excludes != nil && (first || !maps.Equal(s.exclude, s.savedExclude)) {
		var lines []string
		for p := range s.exclude {
			lines = append(lines, pattern.EscapeLine(p))
		}
		if err := s.opt.Excludes.MergeSave(s.opt.Root, lines); err != nil {
			return wrote, err
		}
		s.savedExclude, s.wroteExcludes = maps.Clone(s.exclude), true
		wrote = append(wrote, s.opt.Excludes.Path)
	}
	return wrote, nil
}
