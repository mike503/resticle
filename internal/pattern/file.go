package pattern

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// LoadExcludeFiles reads restic-style exclude files in order and returns
// the combined pattern list (comments and blanks skipped, env expanded).
// Files are never written. Duplicate lines are kept (order matters for !).
func LoadExcludeFiles(paths []string) ([]string, error) {
	var out []string
	for _, path := range paths {
		lines, err := loadExcludeFile(path)
		if err != nil {
			return nil, err
		}
		out = append(out, lines...)
	}
	return out, nil
}

func loadExcludeFile(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("exclude-file %s: %w", path, err)
	}
	defer f.Close()

	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = os.ExpandEnv(line)
		if line == "" {
			continue
		}
		lines = append(lines, line)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("exclude-file %s: %w", path, err)
	}
	return lines, nil
}
