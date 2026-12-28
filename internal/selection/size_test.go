package selection

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mike503/resticle/internal/excludefile"
	"github.com/mike503/resticle/internal/includefile"
)

func sizeFixture(t *testing.T, includes, excludes string) (*Selection, string) {
	t.Helper()
	d := t.TempDir()
	for name, size := range map[string]int{
		"data/bar/a": 1, "data/foo/bar/b": 10, "data/foo/bar/x.log": 100,
		"data/foo/baz/c": 1000, "data/marked/.nobackup": 0, "data/marked/big": 10000,
	} {
		p := filepath.Join(d, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, make([]byte, size), 0o644)
	}
	expand := func(s string) []byte { return []byte(strings.ReplaceAll(s, "$D", d)) }
	_ = os.WriteFile(filepath.Join(d, "in"), expand(includes), 0o644)
	_ = os.WriteFile(filepath.Join(d, "ex"), expand(excludes), 0o644)
	ex, err := excludefile.Open(filepath.Join(d, "ex"))
	if err != nil {
		t.Fatal(err)
	}
	in, err := includefile.Open(filepath.Join(d, "in"))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(d, "data")
	return New(Options{Root: root, Excludes: ex, Includes: in}), root
}

// The size of each folder is the sum of the files restic would take from it.
func TestSizeMatchesIncluded(t *testing.T) {
	s, root := sizeFixture(t, "$D/data/foo\n$D/data/marked\n", "*.log\n")
	var stop atomic.Bool
	var seen atomic.Int64
	s.Scan(root)(&stop, &seen)
	_ = filepath.WalkDir(root, func(dir string, e fs.DirEntry, _ error) error {
		if !e.IsDir() {
			return nil
		}
		var want int64
		_ = filepath.WalkDir(dir, func(p string, f fs.DirEntry, _ error) error {
			if !f.IsDir() && s.Included(p) {
				info, _ := f.Info()
				want += info.Size()
			}
			return nil
		})
		s.Scan(dir)(&stop, &seen)
		if got, _, ok := s.Size(dir); ok && got != want {
			t.Errorf("%s: size %d, want %d", dir, got, want)
		}
		return nil
	})
	if got, _, ok := s.Size(root); !ok || got != 1010 {
		t.Errorf("root size %d %v, want 1010", got, ok)
	}
}

// A literal exclude left on an unlisted parent must not block or multiply.
func TestTickUnderOldExclude(t *testing.T) {
	s, root := sizeFixture(t, "", "$D/data/foo\n")
	note, err := s.Tick(filepath.Join(root, "foo", "bar"), true)
	if err != nil || !strings.Contains(note, "removed the old exclude") {
		t.Fatalf("note %q err %v", note, err)
	}
	if len(s.exclude) != 0 || !s.include[filepath.Join(root, "foo", "bar")] {
		t.Errorf("excludes %v includes %v", s.exclude, s.include)
	}
}
