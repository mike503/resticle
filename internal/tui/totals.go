package tui

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

// totals remembers whole folder sizes, whatever is selected in them.
type totals struct{ m sync.Map }

func (t *totals) get(path string) (int64, bool) {
	v, ok := t.m.Load(path)
	if !ok {
		return 0, false
	}
	return v.(int64), true
}

// forget drops path, everything in it and the folders above it.
func (t *totals) forget(path string) {
	sep := string(filepath.Separator)
	under := func(a, b string) bool {
		return a == b || strings.HasPrefix(a, strings.TrimSuffix(b, sep)+sep)
	}
	t.m.Range(func(k, _ any) bool {
		if p := k.(string); under(p, path) || under(path, p) {
			t.m.Delete(p)
		}
		return true
	})
}

// count adds up the regular files under dir. Unreadable parts count as nothing.
func (t *totals) count(dir string, stop *atomic.Bool, seen *atomic.Int64) (int64, bool) {
	if b, ok := t.get(dir); ok {
		return b, true
	}
	entries, _ := os.ReadDir(dir)
	var sum int64
	for _, e := range entries {
		if stop.Load() {
			return 0, false
		}
		seen.Add(1)
		switch {
		case e.IsDir():
			b, ok := t.count(filepath.Join(dir, e.Name()), stop, seen)
			if !ok {
				return 0, false
			}
			sum += b
		case e.Type().IsRegular():
			if info, err := e.Info(); err == nil {
				sum += info.Size()
			}
		}
	}
	t.m.Store(dir, sum)
	return sum, true
}
