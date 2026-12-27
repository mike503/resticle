package excludefile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mike503/resticle/internal/pattern"
)

// PatternFromCLI turns a user path or glob into a restic exclude-file line.
// Existing filesystem paths (and absolute/relative paths that are not globs)
// are stored as escaped absolute paths. Bare globs such as `*.log` are kept.
// include=true prefixes `!`. A leading `!` on arg is preserved.
func PatternFromCLI(arg string, include bool) (string, error) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return "", fmt.Errorf("empty path")
	}
	negated := strings.HasPrefix(arg, "!")
	raw := strings.TrimSpace(strings.TrimPrefix(arg, "!"))
	if raw == "" {
		return "", fmt.Errorf("empty path")
	}

	pat, err := cliBody(raw)
	if err != nil {
		return "", err
	}
	if include || negated {
		if !strings.HasPrefix(pat, "!") {
			pat = "!" + pat
		}
	}
	return pat, nil
}

func cliBody(raw string) (string, error) {
	looksGlob := strings.ContainsAny(raw, `*?[]`)
	_, statErr := os.Lstat(raw)
	exists := statErr == nil
	if looksGlob && !exists {
		return raw, nil
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(pattern.EscapeLine(filepath.Clean(abs)), "$", "$$"), nil
}

// CandidatesForRemove returns exact lines that --remove should drop for arg.
func CandidatesForRemove(arg string) []string {
	arg = strings.TrimSpace(arg)
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	add(arg)
	if p, err := PatternFromCLI(arg, false); err == nil {
		add(p)
		add("!" + strings.TrimPrefix(p, "!"))
	}
	if p, err := PatternFromCLI(arg, true); err == nil {
		add(p)
	}
	return out
}
