// Package selection answers "what would restic back up" for the tree and check,
// and turns ticking or unticking a path into include/exclude file lines.
//
// The restic 0.20.0 behaviour mirrored here: a target (source, or include-file
// match) is always backed up itself; excludes and markers only filter what is
// found inside a target, and markers above a target are ignored.
package selection

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/mike503/resticle/internal/pattern"
)

// Coverage says how much of a path is backed up.
type Coverage int

const (
	// Unknown means not determined (not scanned yet, or unreadable).
	Unknown Coverage = iota
	None
	Full
	Partial
)

// rules is an immutable snapshot, safe to scan from another goroutine.
type rules struct {
	include bool
	matcher *pattern.Matcher
	markers *pattern.Markers
	targets map[string]string // include mode: existing path -> include line
	below   map[string]bool   // include mode: ancestors of targets
	oneFS   bool              // --one-file-system
	mounts  map[string]bool   // paths allowed to be mount points (sources)

	// Memos for the goroutine that owns the Selection; scans do not use them.
	verdicts map[string]verdict
	blocked  map[string]string

	mu    sync.Mutex
	cache map[string]Coverage
}

func (r *rules) cached(path string) (Coverage, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.cache[path]
	return c, ok
}

func (r *rules) store(path string, c Coverage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cache[path] = c
}

// blocks returns why nothing found inside dir is backed up, or "". It is asked
// on every redraw, so it is memoised; only the owning goroutine may call it.
func (r *rules) blocks(dir string) string {
	why, ok := r.blocked[dir]
	if !ok {
		if why = r.markers.Detect(dir); why == "" {
			why = r.mountBlocks(dir)
		}
		r.blocked[dir] = why
	}
	return why
}

// blocksListed is blocks for a scan, which has dir's listing: the disk is only
// probed for a marker the listing contains.
func (r *rules) blocksListed(dir string, entries []os.DirEntry) string {
	for _, e := range entries {
		if r.markers.MayTag(e.Name()) {
			if name := r.markers.Detect(dir); name != "" {
				return name
			}
			break
		}
	}
	return r.mountBlocks(dir)
}

func (r *rules) mountBlocks(dir string) string {
	if r.oneFS && !r.mounts[dir] && r.targets[dir] == "" && isMountPoint(dir) {
		return "--one-file-system"
	}
	return ""
}

type verdict struct {
	admitted bool   // restic would back this path up
	covered  bool   // include mode: at or under a target (excluded or not)
	line     string // include line covering it
	why      string // pattern or marker that excludes it
}

// eval applies the rules from the filesystem root down to path. It is memoised
// and must only be called from the goroutine that owns the Selection.
func (r *rules) eval(path string) verdict {
	path = filepath.Clean(path)
	if v, ok := r.verdicts[path]; ok {
		return v
	}
	parent := filepath.Dir(path)
	v := verdict{admitted: !r.include, covered: !r.include}
	if parent != path {
		v = r.eval(parent)
	}
	switch line := r.targets[path]; {
	case line != "":
		v = verdict{admitted: true, covered: true, line: line}
	case !v.admitted || parent == path:
	case r.matcher.Excludes(path):
		v.admitted, v.why = false, r.matcher.MatchingPattern(path)
	default:
		if why := r.blocks(parent); why != "" && !r.isMarkerFile(path, why) {
			v.admitted, v.why = false, why
		}
	}
	r.verdicts[path] = v
	return v
}

func (r *rules) isMarkerFile(path, marker string) bool {
	return filepath.Base(path) == marker && r.markers.Detect(filepath.Dir(path)) == marker
}

// scan determines a directory's coverage, stopping as soon as it is partial.
// admitted says whether restic descends into dir as part of a target.
func (r *rules) scan(dir string, admitted bool, stop *atomic.Bool, seen *atomic.Int64) Coverage {
	if c, ok := r.cached(dir); ok {
		return c
	}
	var in, out, unknown bool
	entries, err := os.ReadDir(dir)
	switch {
	case err != nil:
		unknown = admitted || r.below[dir]
		out = !unknown
	case len(entries) == 0:
		in, out = admitted, !admitted
	default:
		blocked := ""
		var excluded func(string) bool
		if admitted {
			blocked = r.blocksListed(dir, entries)
			excluded = r.matcher.In(dir)
		}
		// Targets and their ancestors can only be in a dir that is below.
		below := r.below[dir]
		for _, e := range entries {
			if stop.Load() {
				return Unknown
			}
			seen.Add(1)
			p := ""
			if below || e.IsDir() {
				p = filepath.Join(dir, e.Name())
			}
			isTarget := below && r.targets[p] != ""
			if !admitted && !isTarget && !(below && e.IsDir() && r.below[p]) {
				out = true
			} else {
				a := isTarget || (admitted && blocked == "" && !excluded(e.Name()))
				switch {
				case blocked != "" && !isTarget && e.Name() == blocked:
					continue // kept by restic, but says nothing about the rest
				case e.IsDir():
					switch r.scan(p, a, stop, seen) {
					case Full:
						in = true
					case None:
						out = true
					case Partial:
						in, out = true, true
					default:
						unknown = true
					}
				case a:
					in = true
				default:
					out = true
				}
			}
			if in && out {
				break
			}
		}
	}
	if stop.Load() {
		return Unknown
	}
	c := None
	switch {
	case in && out:
		c = Partial
	case unknown:
		c = Unknown
	case in:
		c = Full
	}
	r.store(dir, c)
	return c
}

// related reports whether a is b, or one contains the other.
func related(a, b string) bool {
	return within(a, b) || within(b, a)
}

// within reports whether path is dir or inside it.
func within(path, dir string) bool {
	if dir == string(filepath.Separator) {
		return true
	}
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}
