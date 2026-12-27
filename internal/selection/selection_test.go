package selection

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mike503/resticle/internal/excludefile"
	"github.com/mike503/resticle/internal/includefile"
	"github.com/mike503/resticle/internal/pattern"
)

type env struct {
	t                *testing.T
	root, excl, incl string
}

// setup creates files under a data root (a trailing / makes an empty dir).
func setup(t *testing.T, files ...string) env {
	t.Helper()
	tmp := t.TempDir()
	e := env{t: t, root: filepath.Join(tmp, "data"), excl: filepath.Join(tmp, "excludes.txt"), incl: filepath.Join(tmp, "includes.txt")}
	for _, f := range files {
		p := filepath.Join(e.root, f)
		if strings.HasSuffix(f, "/") {
			must(t, os.MkdirAll(p, 0o755))
			continue
		}
		must(t, os.MkdirAll(filepath.Dir(p), 0o755))
		must(t, os.WriteFile(p, []byte(f), 0o644))
	}
	return e
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (e env) path(rel string) string { return filepath.Join(e.root, rel) }

// write stores lines, replacing $R with the data root.
func (e env) write(file string, lines ...string) {
	e.t.Helper()
	body := strings.ReplaceAll(strings.Join(lines, "\n")+"\n", "$R", e.root)
	must(e.t, os.WriteFile(file, []byte(body), 0o600))
}

func (e env) read(file string) []string {
	e.t.Helper()
	b, err := os.ReadFile(file)
	must(e.t, err)
	return strings.Fields(strings.ReplaceAll(string(b), e.root, "$R"))
}

func (e env) open(include bool) *Selection {
	e.t.Helper()
	ex, err := excludefile.Open(e.excl)
	must(e.t, err)
	o := Options{Root: e.root, Excludes: ex, Markers: pattern.DefaultMarkers()}
	if include {
		o.Includes, err = includefile.Open(e.incl)
		must(e.t, err)
	}
	return New(o)
}

func (e env) state(s *Selection, rel string) string {
	p := e.path(rel)
	info, err := os.Lstat(p)
	must(e.t, err)
	if info.IsDir() && s.NeedsScan(p) {
		s.Scan(p)(new(atomic.Bool), new(atomic.Int64))
	}
	st := s.State(p, info.IsDir())
	if st.Locked {
		return "#"
	}
	return map[Coverage]string{Unknown: "?", None: " ", Full: "x", Partial: "-"}[st.Coverage]
}

func (e env) want(s *Selection, states map[string]string) {
	e.t.Helper()
	for rel, want := range states {
		if got := e.state(s, rel); got != want {
			e.t.Errorf("%q: got [%s] want [%s] (%s)", rel, got, want, s.Explain(e.path(rel)))
		}
	}
}

func TestPatternsMakeFolderPartialBeforeItIsOpened(t *testing.T) {
	e := setup(t, "a/deep/x.log", "a/deep/y", "b/y", "c/x.log", "c/keep.log", "m/.nobackup", "m/f", "n/sub/.nobackup", "n/sub/f", "n/y")
	e.write(e.excl, "*.log", "!keep.log")
	s := e.open(false)
	// Unscanned folders are unknown, never assumed full.
	if got := s.State(e.path("a"), true); got.Coverage != Unknown {
		t.Fatalf("before scan: %+v", got)
	}
	e.want(s, map[string]string{"a": "-", "b": "x", "c": "-", "m": "#", "n": "-", "a/deep/x.log": "#", "c/keep.log": "x"})
}

func TestIncludeStates(t *testing.T) {
	e := setup(t, "w/one.db", "w/other", "full/f1", "full/f2", "lit/sub/f", "none/f")
	e.write(e.incl, "$R/*/*.db", "$R/full/f1", "$R/full/f2", "$R/lit", "$R/gone")
	s := e.open(true)
	e.want(s, map[string]string{"w": "-", "full": "x", "lit": "x", "lit/sub/f": "x", "none": " ", "none/f": " ", "": "-"})
}

func TestListedFileOverridesExclude(t *testing.T) {
	e := setup(t, "a/x.log", "a/y", "m/.nobackup", "m/f")
	e.write(e.excl, "*.log")
	e.write(e.incl, "$R/a/x.log", "$R/m")
	s := e.open(true)
	e.want(s, map[string]string{"a/x.log": "x", "a": "-", "m": "#"})
	// The marker folder can still be unlisted.
	_, err := s.Toggle(e.path("m"), true)
	must(t, err)
	_, err = s.Save()
	must(t, err)
	if got := e.read(e.incl); !slices.Equal(got, []string{"$R/a/x.log"}) {
		t.Fatal(got)
	}
}

func TestIncludeToggleAndSave(t *testing.T) {
	e := setup(t, "app/db/a.db", "app/conf", "app/cache/c", "other/f", "w/one.xml")
	e.write(e.incl, "# keep", "$R/w/*.xml", "$R/app/conf", "/elsewhere")
	s := e.open(true)
	toggle := func(rel string, isDir bool) {
		t.Helper()
		_, err := s.Toggle(e.path(rel), isDir)
		must(t, err)
	}
	toggle("app", true) // tick: replaces the line below it
	toggle("app/cache", true)
	e.want(s, map[string]string{"app": "-", "app/cache": " ", "app/db": "x"})
	if _, err := s.Toggle(e.path("w/one.xml"), false); err == nil {
		t.Fatal("wildcard match must not be untickable")
	}
	_, err := s.Save()
	must(t, err)
	if got, want := e.read(e.incl), []string{"#", "keep", "$R/w/*.xml", "/elsewhere", "$R/app"}; !slices.Equal(got, want) {
		t.Fatalf("includes %v", got)
	}
	if got := e.read(e.excl); !slices.Equal(got, []string{"$R/app/cache"}) {
		t.Fatalf("excludes %v", got)
	}
	s = e.open(true)
	toggle("app/cache", true) // tick again lifts the exclude
	e.want(s, map[string]string{"app": "x"})
	toggle("app", true)
	e.want(s, map[string]string{"app": " "})
}

func TestExcludeToggleExpandsExcludedParent(t *testing.T) {
	e := setup(t, "p/q/keep", "p/q/drop", "p/r", "p/s.log")
	e.write(e.excl, "*.log", "$R/p")
	s := e.open(false)
	_, err := s.Toggle(e.path("p/q/keep"), false)
	must(t, err)
	e.want(s, map[string]string{"p": "-", "p/q": "-", "p/q/keep": "x", "p/q/drop": " ", "p/r": " "})
	_, err = s.Save()
	must(t, err)
	if got, want := e.read(e.excl), []string{"$R/p/q/drop", "$R/p/r", "$R/p/s.log", "*.log"}; !slices.Equal(sorted(got), sorted(want)) {
		t.Fatalf("got %v", got)
	}
}

func sorted(s []string) []string { slices.Sort(s); return s }

func TestAwkwardNamesRoundTrip(t *testing.T) {
	names := []string{"[x]", "a*b", "q?", `back\slash`, "$HOME", "trail ", "#h"}
	var files []string
	for _, n := range names {
		files = append(files, n+"/f")
	}
	for _, include := range []bool{false, true} {
		e := setup(t, files...)
		s := e.open(include)
		for _, n := range names {
			_, err := s.Toggle(e.path(n), true)
			must(t, err)
		}
		_, err := s.Save()
		must(t, err)
		s = e.open(include)
		want := map[bool]string{false: " ", true: "x"}[include]
		for _, n := range names {
			e.want(s, map[string]string{n: want})
			_, err := s.Toggle(e.path(n), true) // editable after reload
			must(t, err)
		}
	}
}

// TestMatchesRestic compares Included with what restic actually stores.
func TestMatchesRestic(t *testing.T) {
	bin, err := exec.LookPath("restic")
	if err != nil {
		t.Skip("restic not installed")
	}
	files := []string{"a/x.log", "a/y", "a/sub/z.log", "a/sub/k", "m/.nobackup", "m/f", "m/in/g",
		"ex/inner/h", "ex/i", "[b]/$v", "t /f", "w/1.db", "w/2.db", "c/d/e"}
	cases := map[string][]string{
		"folders":  {"$R/a", "$R/m", "$R/ex", "$R/c"},
		"explicit": {"$R/a", "$R/a/x.log", "$R/m/f", "$R/ex/inner", "$R/w/*.db"},
		"inside":   {"$R/m/in", "$R/a/sub/z.log", `$R/\[b\]`, "$R/t[ ]"},
		"all":      {"$R"},
	}
	for name, lines := range cases {
		t.Run(name, func(t *testing.T) {
			e := setup(t, files...)
			e.write(e.incl, lines...)
			e.write(e.excl, "*.log", "$R/ex", "2.db")
			s := e.open(true)
			dir := t.TempDir()
			run := func(args ...string) string {
				cmd := exec.Command(bin, args...)
				cmd.Env = append(os.Environ(), "RESTIC_REPOSITORY="+dir+"/repo", "RESTIC_PASSWORD=x", "RESTIC_CACHE_DIR="+dir+"/cache")
				out, err := cmd.Output()
				must(t, err)
				return string(out)
			}
			run("init")
			run("backup", "--files-from", e.incl, "--exclude-file", e.excl, "--exclude-if-present", ".nobackup")
			stored := map[string]bool{}
			for _, l := range strings.Split(run("ls", "latest"), "\n") {
				stored[l] = true
			}
			for _, f := range files {
				// Marker files are kept by restic.
				if got := s.Included(e.path(f)); got != stored[e.path(f)] {
					t.Errorf("%q: resticle says %v, restic stored %v", f, got, stored[e.path(f)])
				}
			}
		})
	}
}
