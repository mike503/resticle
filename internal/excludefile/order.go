package excludefile

import (
	"sort"
	"strings"
)

// OrderLines rewrites exclude-file lines into a stable order:
//  1. comments (first-seen order, de-duplicated)
//  2. patterns sorted alphabetically by the text after a leading '!'
//
// '!' is ignored for the sort key so a carve-out stays next to the path it
// re-includes. When two lines share that key, the exclude is written before
// the '!'. Alphabetical order alone is not safe: restic last-match-wins, and
// a '!' on a directory also re-includes descendants.
func OrderLines(lines []string) []string {
	var comments, patterns []string
	seenC := map[string]bool{}
	seenP := map[string]bool{}

	for _, raw := range lines {
		trim := strings.TrimSpace(raw)
		if trim == "" {
			continue
		}
		if strings.HasPrefix(trim, "#") {
			if !seenC[trim] {
				seenC[trim] = true
				comments = append(comments, trim)
			}
			continue
		}
		if !seenP[trim] {
			seenP[trim] = true
			patterns = append(patterns, trim)
		}
	}
	sort.SliceStable(patterns, func(i, j int) bool {
		ki, kj := sortKey(patterns[i]), sortKey(patterns[j])
		if ki != kj {
			return ki < kj
		}
		// Same path: exclude before re-include.
		return !strings.HasPrefix(patterns[i], "!") && strings.HasPrefix(patterns[j], "!")
	})

	var out []string
	out = append(out, comments...)
	if len(comments) > 0 && len(patterns) > 0 {
		out = append(out, "")
	}
	out = append(out, patterns...)
	return out
}

func sortKey(line string) string {
	return strings.TrimPrefix(line, "!")
}
