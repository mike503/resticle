//go:build scenario

package scenarios

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// Environment:
//
//	RESTICLE_BIN          binary under test (default: built from this tree)
//	RESTICLE_REPORT       where to write the HTML report
//	RESTICLE_REQUIRE_ALL  set to 1 to fail when a scenario cannot run (CI)
var (
	binPath string
	results []*result
)

type scenario struct {
	group   string
	title   string
	failure bool   // an error or refusal path
	what    string // what happens, in plain words
	why     string // why anyone should care
	needs   string // extra tool, e.g. "tmux"
	run     func(s *S)
}

type step struct {
	Kind  string // command, session, file, screen
	Label string
	Body  string
	Exit  int
}

type check struct {
	Expect   string
	Observed string
	OK       bool
}

type result struct {
	ID, Group, Title string
	Failure          bool
	What, Why        string
	Status           string // pass, fail, skip
	Note             string
	Steps            []step
	Checks           []check
	Duration         time.Duration
}

// S is one running scenario.
type S struct {
	t   *testing.T
	r   *result
	dir string // scratch directory, shown as $WORK
}

func TestMain(m *testing.M) {
	code := func() int {
		tmp, err := os.MkdirTemp("", "resticle-scenarios-")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		defer os.RemoveAll(tmp)
		binPath = os.Getenv("RESTICLE_BIN")
		if binPath == "" {
			binPath = filepath.Join(tmp, "resticle")
			build := exec.Command("go", "build", "-o", binPath, "../../cmd/resticle")
			build.Stderr = os.Stderr
			if err := build.Run(); err != nil {
				fmt.Fprintln(os.Stderr, "build:", err)
				return 1
			}
		}
		if binPath, err = filepath.Abs(binPath); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		code := m.Run()
		if path := os.Getenv("RESTICLE_REPORT"); path != "" && len(results) > 0 {
			if !filepath.IsAbs(path) {
				path = filepath.Join("..", "..", path) // relative to the repo root
			}
			if err := writeReport(path, results); err != nil {
				fmt.Fprintln(os.Stderr, "report:", err)
				return 1
			}
			fmt.Println("report:", filepath.Clean(path))
		}
		return code
	}()
	os.Exit(code)
}

func TestScenarios(t *testing.T) {
	all := slices.Concat(backupScenarios, rmScenarios, includeScenarios, excludeScenarios, treeScenarios, setupScenarios)
	for i, sc := range all {
		id := fmt.Sprintf("%03d", i+1)
		t.Run(id+" "+sc.title, func(t *testing.T) {
			r := &result{ID: id, Group: sc.group, Title: sc.title, Failure: sc.failure, What: sc.what, Why: sc.why, Status: "pass"}
			results = append(results, r)
			start := time.Now()
			defer func() {
				r.Duration = time.Since(start)
				switch {
				case t.Failed():
					r.Status = "fail"
				case t.Skipped():
					r.Status = "skip"
				}
			}()
			for _, tool := range []string{"restic", sc.needs} {
				if _, err := exec.LookPath(tool); tool != "" && err != nil {
					r.Note = tool + " is not installed"
					if os.Getenv("RESTICLE_REQUIRE_ALL") == "1" {
						t.Fatal(r.Note)
					}
					t.Skip(r.Note)
				}
			}
			// A short path keeps terminal screens from being cut off.
			dir, err := os.MkdirTemp("", "rs")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
			sc.run(&S{t: t, r: r, dir: dir})
			if len(r.Checks) == 0 {
				t.Fatal("scenario checked nothing")
			}
		})
	}
}

// --- files -----------------------------------------------------------------

// Path returns an absolute path inside the scratch directory.
func (s *S) Path(rel string) string { return filepath.Join(s.dir, rel) }

func (s *S) must(err error) {
	s.t.Helper()
	if err != nil {
		s.r.Note = s.scrub(err.Error())
		s.t.Fatal(err)
	}
}

// Files creates sample files; a trailing / makes an empty directory.
func (s *S) Files(rels ...string) {
	s.t.Helper()
	for _, rel := range rels {
		if strings.HasSuffix(rel, "/") {
			s.must(os.MkdirAll(s.Path(rel), 0o755))
			continue
		}
		s.Write(rel, "content of "+rel+"\n")
	}
}

// Write stores body, replacing $WORK with the scratch directory.
func (s *S) Write(rel, body string) {
	s.t.Helper()
	s.must(os.MkdirAll(filepath.Dir(s.Path(rel)), 0o755))
	s.must(os.WriteFile(s.Path(rel), []byte(strings.ReplaceAll(body, "$WORK", s.dir)), 0o600))
}

// Config writes config.yml with one local repository plus extra settings.
func (s *S) Config(extra string) {
	s.t.Helper()
	s.Write("config.yml", "hostname: testhost\nresticle:\n  auto_update: false\nrestic:\n  auto_update: false\n"+
		"repositories:\n  main:\n    location: $WORK/repo\n    password: demo-password\n"+extra)
	s.Show("config.yml")
}

func (s *S) Read(rel string) string {
	s.t.Helper()
	b, err := os.ReadFile(s.Path(rel))
	s.must(err)
	return s.scrub(string(b))
}

// Show records a file in the report and returns it.
func (s *S) Show(rel string) string {
	s.t.Helper()
	body := s.Read(rel)
	s.r.Steps = append(s.r.Steps, step{Kind: "file", Label: rel, Body: body})
	return body
}

// --- commands --------------------------------------------------------------

var (
	whoWhere = regexp.MustCompile(`( by )\S+@`)
	ansi     = regexp.MustCompile("\x1b\\[[0-9;]*m")
	reverse  = regexp.MustCompile("\x1b\\[([0-9]+;)*7(;[0-9]+)*m")
)

// scrub removes scratch and user details from anything shown in the report.
func (s *S) scrub(out string) string {
	out = strings.ReplaceAll(out, s.dir, "$WORK")
	return whoWhere.ReplaceAllString(out, "${1}user@")
}

func (s *S) env() []string {
	return append(os.Environ(),
		"RESTICLE_CONFIG="+s.Path("config.yml"),
		"RESTICLE_EXCLUDES_FILE="+s.Path("excludes.txt"),
		"RESTICLE_OUTPUT=",
		"RESTIC_CACHE_DIR="+s.Path("cache"),
		"RESTIC_REPOSITORY="+s.Path("repo"),
		"RESTIC_PASSWORD=demo-password",
		// The TUI drops colour, and with it the visible cursor, when these are set.
		"CI=",
		"NO_COLOR=",
	)
}

func (s *S) exec(record bool, name, bin string, args ...string) (string, int) {
	s.t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = s.env()
	cmd.Dir = s.dir
	raw, err := cmd.CombinedOutput()
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	} else {
		s.must(err)
	}
	out := s.scrub(string(raw))
	if record {
		line := s.scrub(name)
		for _, a := range args {
			a = s.scrub(a)
			if strings.ContainsAny(a, " *?[]!") {
				a = "'" + a + "'"
			}
			line += " " + a
		}
		s.r.Steps = append(s.r.Steps, step{Kind: "command", Label: line, Body: out, Exit: code})
	}
	return out, code
}

// Run runs the binary under test.
func (s *S) Run(args ...string) (string, int) {
	s.t.Helper()
	return s.exec(true, "resticle", binPath, args...)
}

// Restic runs restic directly, to prove what resticle did.
func (s *S) Restic(args ...string) (string, int) {
	s.t.Helper()
	return s.exec(true, "restic", "restic", args...)
}

// Init creates the repository without cluttering the report.
func (s *S) Init() {
	s.t.Helper()
	if out, code := s.exec(false, "restic", "restic", "init"); code != 0 {
		s.t.Fatal(out)
	}
}

// --- checks ----------------------------------------------------------------

// Check records an expectation and what was actually seen.
func (s *S) Check(expect string, ok bool, observed string) {
	s.t.Helper()
	s.r.Checks = append(s.r.Checks, check{Expect: s.scrub(expect), Observed: s.scrub(observed), OK: ok})
	if !ok {
		s.t.Errorf("%s: %s", expect, observed)
	}
}

func (s *S) Exit(got, want int) {
	s.t.Helper()
	s.Check(fmt.Sprintf("exit status is %d", want), got == want, fmt.Sprintf("exit status %d", got))
}

func (s *S) Has(where, out, want string) {
	s.t.Helper()
	want = s.scrub(want)
	ok := strings.Contains(out, want)
	seen := "found"
	if !ok {
		seen = "not found in:\n" + out
	}
	s.Check(fmt.Sprintf("%s contains %q", where, want), ok, seen)
}

func (s *S) Lacks(where, out, unwanted string) {
	s.t.Helper()
	unwanted = s.scrub(unwanted)
	ok := !strings.Contains(out, unwanted)
	seen := "absent"
	if !ok {
		seen = "present in:\n" + out
	}
	s.Check(fmt.Sprintf("%s does not contain %q", where, unwanted), ok, seen)
}

// Stored checks which sample files are and are not in the latest snapshot.
func (s *S) Stored(in, out []string) {
	s.t.Helper()
	listing, code := s.Restic("ls", "latest")
	s.Exit(code, 0)
	stored := map[string]bool{}
	for _, l := range strings.Split(listing, "\n") {
		stored[l] = true
	}
	for _, f := range in {
		got := stored["$WORK/"+f]
		s.Check(f+" is in the snapshot", got, map[bool]string{true: "present", false: "missing"}[got])
	}
	for _, f := range out {
		got := stored["$WORK/"+f]
		s.Check(f+" is not in the snapshot", !got, map[bool]string{true: "present", false: "absent"}[got])
	}
}

// --- terminal UI -----------------------------------------------------------

// Term is a resticle process in its own tmux server.
type Term struct {
	s      *S
	socket string
}

// Terminal starts resticle with args in a 100x20 terminal.
func (s *S) Terminal(args ...string) *Term {
	s.t.Helper()
	if runtime.GOOS == "windows" {
		s.t.Skip("needs a Unix terminal")
	}
	tm := &Term{s: s, socket: fmt.Sprintf("resticle-%d-%s", os.Getpid(), s.r.ID)}
	quote := func(v string) string { return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'" }
	line := quote(binPath)
	shown := "resticle"
	for _, a := range args {
		line += " " + quote(a)
		shown += " " + s.scrub(a)
	}
	cmd := exec.Command("tmux", "-L", tm.socket, "-f", "/dev/null", "new-session", "-d", "-x", "100", "-y", "20", line+"; sleep 60")
	cmd.Env = append(s.env(), "LANG=C.UTF-8", "LC_ALL=C.UTF-8")
	cmd.Dir = s.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		s.t.Fatalf("tmux: %v: %s", err, out)
	}
	s.t.Cleanup(func() { _ = exec.Command("tmux", "-L", tm.socket, "kill-server").Run() })
	s.r.Steps = append(s.r.Steps, step{Kind: "session", Label: shown})
	return tm
}

func (tm *Term) capture() string {
	out, _ := exec.Command("tmux", "-L", tm.socket, "capture-pane", "-p").Output()
	return strings.TrimRight(tm.s.scrub(string(out)), "\n ")
}

// Wait polls until cond holds, and returns that screen.
func (tm *Term) Wait(what string, cond func(screen string) bool) string {
	tm.s.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		screen := tm.capture()
		if cond(screen) {
			return screen
		}
		if time.Now().After(deadline) {
			tm.s.t.Fatalf("timed out waiting for %s:\n%s", what, screen)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Ready waits for the tree to be drawn with every visible folder resolved.
func (tm *Term) Ready() string {
	tm.s.t.Helper()
	return tm.Wait("a resolved tree", func(sc string) bool {
		return strings.Contains(sc, "q quit") && !strings.Contains(sc, "[?]")
	})
}

func (tm *Term) Keys(keys ...string) {
	tm.s.t.Helper()
	for _, k := range keys {
		tm.s.must(exec.Command("tmux", "-L", tm.socket, "send-keys", k).Run())
		time.Sleep(120 * time.Millisecond)
	}
}

// cursorRow is the row drawn in reverse video.
func (tm *Term) cursorRow() string {
	out, _ := exec.Command("tmux", "-L", tm.socket, "capture-pane", "-p", "-e").Output()
	for _, line := range strings.Split(string(out), "\n") {
		if reverse.MatchString(line) {
			return ansi.ReplaceAllString(line, "")
		}
	}
	return ""
}

// Select moves the cursor to the named row.
func (tm *Term) Select(name string) {
	tm.s.t.Helper()
	row := regexp.MustCompile(`\s` + regexp.QuoteMeta(name) + `(/|\s|$)`)
	for range 20 {
		tm.Keys("Up")
	}
	for range 40 {
		if row.MatchString(tm.cursorRow()) {
			return
		}
		tm.Keys("Down")
	}
	tm.s.t.Fatalf("row %q not found:\n%s", name, tm.capture())
}

// Screen records the current screen in the report and returns it.
func (tm *Term) Screen(label string) string {
	tm.s.t.Helper()
	time.Sleep(150 * time.Millisecond)
	screen := tm.capture()
	tm.Record(label, screen)
	return screen
}

// Record puts a screen already captured into the report. Use it for passing
// states, which a second capture could miss.
func (tm *Term) Record(label, screen string) {
	tm.s.r.Steps = append(tm.s.r.Steps, step{Kind: "screen", Label: label, Body: screen})
}

// Row checks the checkbox drawn beside name.
func (tm *Term) Row(screen, name, symbol string) {
	tm.s.t.Helper()
	m := regexp.MustCompile(`(?m)^\s*(\[.\])\s+\S+\s+` + regexp.QuoteMeta(name) + `(/|\s|$)`).FindStringSubmatch(screen)
	got := "row not on screen"
	if m != nil {
		got = m[1]
	}
	tm.s.Check(fmt.Sprintf("%s is shown as %s", name, symbol), got == symbol, got)
}

// Quit presses q, discarding any unsaved changes at the popup.
func (tm *Term) Quit() {
	tm.s.t.Helper()
	tm.Keys("q")
	sc := tm.Wait("the exit question or the exit", func(sc string) bool {
		return strings.Contains(sc, "Exit without") || !strings.Contains(sc, "q quit")
	})
	if strings.Contains(sc, "Exit without") {
		tm.Keys("Right", "Enter")
		tm.Exited()
	}
}

// Save presses s and waits for the confirmation.
func (tm *Term) Save() {
	tm.s.t.Helper()
	tm.Keys("s")
	tm.Wait("the save", func(sc string) bool { return strings.Contains(sc, "saved ") })
}

// Exited waits for resticle itself to finish.
func (tm *Term) Exited() {
	tm.s.t.Helper()
	tm.Wait("resticle to exit", func(sc string) bool { return !strings.Contains(sc, "q quit") })
}
