// Package includefile reads and edits the restic --files-from list used by
// include mode. Lines keep their order; only literal paths are ever managed.
package includefile

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mike503/resticle/internal/excludefile"
	"github.com/mike503/resticle/internal/pattern"
)

// Doc is the on-disk include file.
type Doc struct {
	Path     string
	Lines    []string // raw, including blanks and comments
	Created  bool
	Writable bool
}

// Entry is one effective (non-blank, non-comment) line.
type Entry struct {
	Line    string // trimmed, as restic reads it
	Literal string // cleaned path when the line has no wildcard, else ""
}

// Open loads path, creating an empty 0600 file when it is missing.
func Open(path string) (*Doc, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	created := false
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			return nil, fmt.Errorf("create %s: %w", path, err)
		}
		created = true
	}
	d, err := Load(path)
	if err != nil {
		return nil, err
	}
	d.Created = created
	return d, nil
}

// Load reads an existing include file and validates every line.
func Load(path string) (*Doc, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	d := &Doc{Path: path}
	if s := strings.TrimSuffix(string(body), "\n"); s != "" {
		d.Lines = strings.Split(s, "\n")
	}
	for i, raw := range d.Lines {
		if e, ok := parse(raw); ok {
			if err := Validate(e.Line); err != nil {
				return nil, fmt.Errorf("%s:%d: %w", path, i+1, err)
			}
		}
	}
	if f, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
		d.Writable = true
		_ = f.Close()
	}
	return d, nil
}

// Validate rejects lines that cannot work as include entries.
func Validate(line string) error {
	if strings.HasPrefix(line, "!") {
		return fmt.Errorf("%q: ! is not supported in the include file (use the exclude file)", line)
	}
	if !filepath.IsAbs(line) {
		return fmt.Errorf("%q: must be an absolute path", line)
	}
	if _, err := filepath.Match(line, ""); err != nil {
		return fmt.Errorf("%q: bad wildcard pattern", line)
	}
	return nil
}

func parse(raw string) (Entry, bool) {
	line := strings.TrimSpace(raw)
	if line == "" || strings.HasPrefix(line, "#") {
		return Entry{}, false
	}
	e := Entry{Line: line}
	if p, ok := pattern.UnescapeLine(line); ok {
		e.Literal = filepath.Clean(p)
	}
	return e, true
}

// Entries returns the effective lines in file order.
func (d *Doc) Entries() []Entry {
	var out []Entry
	for _, raw := range d.Lines {
		if e, ok := parse(raw); ok {
			out = append(out, e)
		}
	}
	return out
}

// Matches returns the existing paths a line selects, as restic expands it.
func (e Entry) Matches() []string {
	m, err := filepath.Glob(e.Line)
	if err != nil {
		return nil
	}
	for i := range m {
		m[i] = filepath.Clean(m[i])
	}
	return m
}

// Targets maps every existing selected path to the first line selecting it.
func (d *Doc) Targets() map[string]string {
	out := map[string]string{}
	for _, e := range d.Entries() {
		for _, p := range e.Matches() {
			if _, ok := out[p]; !ok {
				out[p] = e.Line
			}
		}
	}
	return out
}

// Add appends line unless already present.
func (d *Doc) Add(line string) (bool, error) {
	if err := Validate(line); err != nil {
		return false, err
	}
	for _, e := range d.Entries() {
		if e.Line == line {
			return false, nil
		}
	}
	return true, d.write(append(slices.Clone(d.Lines), line))
}

// Remove drops lines equal to line.
func (d *Doc) Remove(line string) (bool, error) {
	kept := slices.DeleteFunc(slices.Clone(d.Lines), func(raw string) bool {
		return strings.TrimSpace(raw) == line
	})
	if len(kept) == len(d.Lines) {
		return false, nil
	}
	return true, d.write(kept)
}

// Save makes the literal paths that managed accepts equal to want. Kept lines
// stay where they are, everything else is untouched, new paths go at the end.
func (d *Doc) Save(managed func(path string) bool, want map[string]bool) error {
	var lines []string
	have := map[string]bool{}
	for _, raw := range d.Lines {
		if e, ok := parse(raw); ok && e.Literal != "" && managed(e.Literal) {
			if !want[e.Literal] {
				continue
			}
			have[e.Literal] = true
		}
		lines = append(lines, raw)
	}
	var added []string
	for p := range want {
		if !have[p] {
			added = append(added, pattern.EscapeLine(p))
		}
	}
	slices.Sort(added)
	return d.write(append(lines, added...))
}

func (d *Doc) write(lines []string) error {
	if !d.Writable {
		return fmt.Errorf("%s: not writable", d.Path)
	}
	body := ""
	if len(lines) > 0 {
		body = strings.Join(lines, "\n") + "\n"
	}
	if err := excludefile.WriteFile(d.Path, body); err != nil {
		return err
	}
	d.Lines = lines
	return nil
}

// LineFromCLI turns a user path or wildcard into an include line. Existing
// paths are written literally; anything else containing a wildcard is kept as
// one. Relative arguments are made absolute, since restic resolves include
// lines against its working directory.
func LineFromCLI(arg string) (string, error) {
	arg = strings.TrimLeft(arg, " \t")
	if arg == "" {
		return "", fmt.Errorf("empty path")
	}
	if strings.HasPrefix(arg, "!") {
		return "", fmt.Errorf("%q: ! is not supported in the include file (use resticle exclude)", arg)
	}
	_, statErr := os.Lstat(arg)
	abs, err := filepath.Abs(arg)
	if err != nil {
		return "", err
	}
	if statErr != nil && strings.ContainsAny(arg, "*?[") {
		return abs, nil
	}
	if strings.ContainsAny(abs, "\n\r") {
		return "", fmt.Errorf("%q: names containing a newline cannot be listed", arg)
	}
	return pattern.EscapeLine(abs), nil
}
