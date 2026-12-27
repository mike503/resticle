package excludefile

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mike503/resticle/internal/pattern"
)

// Doc is the on-disk exclude file: raw lines preserved for merge-save.
type Doc struct {
	Path     string
	RawLines []string // including blanks and comments
	Created  bool     // true if we created the file this session
	Writable bool
}

// Open ensures the file exists (0600), reports create/writable, and loads lines.
func Open(path string) (*Doc, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	d := &Doc{Path: path}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			return nil, fmt.Errorf("create %s: %w", path, err)
		}
		d.Created = true
		d.Writable = true
		d.RawLines = nil
		return d, nil
	} else if err != nil {
		return nil, err
	}

	return loadExisting(d)
}

// OpenRead loads an existing exclude file without creating it.
func OpenRead(path string) (*Doc, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	d := &Doc{Path: path}
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	return loadExisting(d)
}

func loadExisting(d *Doc) (*Doc, error) {
	f, err := os.Open(d.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		d.RawLines = append(d.RawLines, sc.Text())
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}

	wf, err := os.OpenFile(d.Path, os.O_WRONLY, 0)
	if err != nil {
		d.Writable = false
	} else {
		d.Writable = true
		_ = wf.Close()
	}
	return d, nil
}

// Patterns returns restic-effective patterns (no blanks/comments; env expanded).
func (d *Doc) Patterns() []string {
	if d == nil {
		return nil
	}
	var out []string
	for _, raw := range d.RawLines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = pattern.ExpandEnv(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// SplitForRoot separates lines into glob/global patterns vs absolute paths
// under root (syncable with the tree). Absolute paths outside root stay in
// "other" (preserved, applied if the matcher hits them).
func (d *Doc) SplitForRoot(root string) (globs []string, paths []string) {
	root = filepath.Clean(root)
	for _, p := range d.Patterns() {
		if IsSyncPath(p, root) {
			paths = append(paths, filepath.Clean(p))
		} else {
			globs = append(globs, p)
		}
	}
	return globs, paths
}

// IsSyncPath reports whether line is an absolute filesystem path under root
// with no unescaped glob metacharacters — i.e. something the tree can round-trip.
func IsSyncPath(line, root string) bool {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "!") {
		return false
	}
	path, ok := pattern.UnescapeLine(line)
	if !ok || !filepath.IsAbs(path) {
		return false
	}
	p := filepath.Clean(path)
	root = filepath.Clean(root)
	if p == root || root == string(filepath.Separator) {
		return true
	}
	return strings.HasPrefix(p, root+string(filepath.Separator))
}

// MergeSave rewrites the file: drop absolute-under-root paths, append generated
// paths, then OrderLines (comments, then patterns sorted ignoring '!').
// Keeps path+".prev".
func (d *Doc) MergeSave(root string, generated []string) error {
	if d == nil {
		return fmt.Errorf("nil document")
	}
	if !d.Writable {
		return fmt.Errorf("%s: not writable", d.Path)
	}
	root = filepath.Clean(root)

	var kept []string
	for _, raw := range d.RawLines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			kept = append(kept, raw)
			continue
		}
		expanded := pattern.ExpandEnv(trimmed)
		if IsSyncPath(expanded, root) {
			continue // drop; replaced by generated
		}
		kept = append(kept, raw)
	}

	// Drop trailing blank lines before appending paths for a tidy file.
	for len(kept) > 0 && strings.TrimSpace(kept[len(kept)-1]) == "" {
		kept = kept[:len(kept)-1]
	}

	for _, line := range uniqueSortedClean(generated) {
		// restic expands variables in exclude files.
		kept = append(kept, strings.ReplaceAll(line, "$", "$$"))
	}
	kept = OrderLines(kept)

	body := ""
	if len(kept) > 0 {
		body = strings.Join(kept, "\n") + "\n"
	}
	if err := WriteFile(d.Path, body); err != nil {
		return err
	}
	d.RawLines = kept
	return nil
}

func uniqueSortedClean(in []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, p := range in {
		p = filepath.Clean(p)
		if p == "" {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// WriteFile atomically replaces path, keeping the old content in path+".prev".
func WriteFile(path, body string) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".resticle-write-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.WriteString(body); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		// non-fatal on some FS
		_ = err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if _, err := os.Stat(path); err == nil {
		_ = os.Rename(path, path+".prev")
	}
	return os.Rename(tmpName, path)
}
