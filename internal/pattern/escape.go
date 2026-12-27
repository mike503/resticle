package pattern

import (
	"os"
	"strings"
)

// resticGlobMeta are characters with special meaning in restic exclude patterns.
// Paths written as anchored absolute excludes must escape these so a literal
// filename like "file*.txt" does not become a wildcard.
var resticGlobMeta = []byte{'*', '?', '[', ']'}

// EscapePath escapes restic glob metacharacters in a filesystem path so the
// pattern matches the path literally. Backslash escapes are used (restic
// convention on Unix). Spaces are left alone (restic treats them as literal).
func EscapePath(path string) string {
	var b strings.Builder
	b.Grow(len(path) + 8)
	for i := 0; i < len(path); i++ {
		c := path[i]
		if c == '\\' {
			b.WriteByte('\\')
			b.WriteByte('\\')
			continue
		}
		if isGlobMeta(c) {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

func isGlobMeta(c byte) bool {
	for _, m := range resticGlobMeta {
		if c == m {
			return true
		}
	}
	return false
}

// EscapeLine writes path as one line of a --files-from or --exclude-file that
// matches it literally. Trailing whitespace is bracketed because restic trims
// lines. Paths containing newlines cannot be written.
func EscapeLine(path string) string {
	trimmed := strings.TrimRight(path, " \t\v\f")
	out := EscapePath(trimmed)
	for _, c := range path[len(trimmed):] {
		out += "[" + string(c) + "]"
	}
	return out
}

// UnescapeLine reverses EscapeLine. ok is false when line holds a real wildcard.
func UnescapeLine(line string) (path string, ok bool) {
	var b strings.Builder
	for i := 0; i < len(line); i++ {
		switch c := line[i]; c {
		case '*', '?':
			return "", false
		case '[':
			// Only the single-whitespace class that EscapeLine writes.
			if i+2 < len(line) && line[i+2] == ']' && strings.IndexByte(" \t\v\f", line[i+1]) >= 0 {
				b.WriteByte(line[i+1])
				i += 2
				continue
			}
			return "", false
		case '\\':
			if i+1 >= len(line) {
				return "", false
			}
			i++
			b.WriteByte(line[i])
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), true
}

// ExpandEnv expands an exclude-file line the way restic does: $$ is a literal $.
// Include (--files-from) lines are never expanded.
func ExpandEnv(line string) string {
	return os.Expand(line, func(name string) string {
		if name == "$" {
			return "$"
		}
		return os.Getenv(name)
	})
}
