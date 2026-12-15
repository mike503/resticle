package pattern

import "strings"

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
