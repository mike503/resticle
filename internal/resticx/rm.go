package resticx

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/mike503/resticle/internal/config"
	"github.com/mike503/resticle/internal/output"
	"github.com/mike503/resticle/internal/pattern"
)

// RmOptions controls removing paths from existing snapshots.
type RmOptions struct {
	Paths    []string
	Repo     string // empty = all repositories
	AllHosts bool   // default: only this host's snapshots
	DryRun   bool
	Force    bool // do not ask
	Mode     output.Mode
}

type rmEvent struct {
	Event     string   `json:"event"`
	Repo      string   `json:"repo,omitempty"`
	Paths     []string `json:"paths,omitempty"`
	Snapshots *int     `json:"snapshots,omitempty"`
	ExitCode  int      `json:"exit_code"`
}

var wouldModify = regexp.MustCompile(`would modify (\d+) snapshots`)

// Remove rewrites the snapshots that hold the paths, without them, and prunes
// the data nothing uses any more. It previews every repository before changing
// any, and asks first unless forced.
func Remove(cfg *config.Config, opt RmOptions) int {
	var paths, excludes []string
	for _, p := range opt.Paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return fail(opt.Mode, err.Error())
		}
		if filepath.Dir(abs) == abs {
			return fail(opt.Mode, fmt.Sprintf("refusing to remove %s: that is everything", abs))
		}
		paths = append(paths, abs)
		// Escaped, so a name with * or [ cannot match anything else.
		excludes = append(excludes, "--exclude", pattern.EscapeLine(abs))
	}
	if len(paths) == 0 {
		return fail(opt.Mode, "no path given")
	}
	if len(cfg.Repositories) == 0 {
		return fail(opt.Mode, "no repositories configured")
	}
	if opt.Mode.IsJSON() && !opt.Force && !opt.DryRun {
		return fail(opt.Mode, "rm with --output json needs --force or --dry-run")
	}
	bin, err := Lookup(cfg.ResticBinary())
	if err != nil {
		return fail(opt.Mode, fmt.Sprintf("restic not found: %v", err))
	}
	names := cfg.RepoNames()
	if opt.Repo != "" {
		if _, err := cfg.Repo(opt.Repo); err != nil {
			return fail(opt.Mode, err.Error())
		}
		names = []string{opt.Repo}
	}

	rewrite := []string{"rewrite"}
	if opt.AllHosts {
		rewrite = append(rewrite, "--host", "") // also overrides $RESTIC_HOST
	} else {
		rewrite = append(rewrite, "--host", cfg.Hostname)
	}
	rewrite = append(rewrite, excludes...)

	say := func(format string, a ...any) {
		if !opt.Mode.IsJSON() {
			fmt.Fprintf(os.Stderr, format, a...)
		}
	}
	whose := "host " + cfg.Hostname
	if opt.AllHosts {
		whose = "any host"
	}
	for _, p := range paths {
		say("resticle: rm %s\n", p)
	}

	// Preview.
	envs := map[string][]string{}
	var affected []string
	total := 0
	for _, name := range names {
		env, err := EnvForRepo(cfg.Repositories[name])
		if err != nil {
			return fail(opt.Mode, fmt.Sprintf("repo %s: %v", name, err))
		}
		envs[name] = env
		n, code, out := previewRm(bin, env, rewrite)
		if code != 0 {
			fmt.Fprint(os.Stderr, out)
			fail(opt.Mode, fmt.Sprintf("repo %s: preview failed; nothing was changed", name))
			return code
		}
		if opt.Mode.IsJSON() {
			_ = output.Encode(rmEvent{Event: "rm_preview", Repo: name, Paths: paths, Snapshots: &n})
		}
		say("  repo %s: found in %d snapshot(s) from %s\n", name, n, whose)
		if n > 0 {
			affected = append(affected, name)
			total += n
		}
	}
	if len(affected) == 0 {
		return fail(opt.Mode, "not found in any snapshot from "+whose+"; nothing to remove")
	}

	say("\n%s\n", rmLimitations(cfg, paths, opt.AllHosts))
	if opt.DryRun {
		say("resticle: dry run; nothing was changed\n")
		return 0
	}
	if !opt.Force {
		say("Remove from %d snapshot(s) for good? [y/N] ", total)
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "y", "yes":
		default:
			if err == io.EOF {
				say("\nresticle: no answer to read; use --force to remove without asking\n")
			}
			say("resticle: nothing was changed\n")
			return 1
		}
	}

	var codes []int
	for _, name := range affected {
		run := func(args ...string) int {
			var code int
			var err error
			if opt.Mode.IsJSON() {
				code, err = RunJSON(bin, envs[name], name, args...)
			} else {
				code, err = Run(bin, envs[name], args...)
			}
			if err != nil {
				fail(opt.Mode, fmt.Sprintf("repo %s: %v", name, err))
				return 1
			}
			return code
		}
		say("\nresticle: rm repo=%s rewriting snapshots\n", name)
		code := run(append(rewrite, "--forget")...)
		if code != 0 {
			say("resticle: repo %s: restic rewrite exited %d; not pruning\n", name, code)
		} else {
			say("resticle: rm repo=%s pruning unused data\n", name)
			if code = run("prune"); code != 0 {
				say("resticle: repo %s: removed from snapshots, but restic prune exited %d; run it again to free the space\n", name, code)
			}
		}
		if opt.Mode.IsJSON() {
			_ = output.Encode(rmEvent{Event: "rm_done", Repo: name, ExitCode: code})
		}
		codes = append(codes, code)
	}
	code := CombineExit(codes...)
	if code == 0 {
		say("\nresticle: removed. %s\n", stopItReturning(cfg, paths))
	}
	return code
}

// previewRm counts the snapshots a rewrite would change.
func previewRm(bin string, env, rewrite []string) (n, code int, out string) {
	var buf bytes.Buffer
	cmd := exec.Command(bin, append(rewrite, "--dry-run")...)
	cmd.Env = env
	cmd.Stdout, cmd.Stderr, cmd.Stdin = &buf, &buf, os.Stdin
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return 0, ee.ExitCode(), buf.String()
		}
		return 0, 1, err.Error() + "\n"
	}
	if m := wouldModify.FindStringSubmatch(buf.String()); m != nil {
		n, _ = strconv.Atoi(m[1])
	}
	return n, 0, buf.String()
}

// stopItReturning says how to keep a removed path out of the next backup.
func stopItReturning(cfg *config.Config, paths []string) string {
	quoted := "'" + strings.ReplaceAll(paths[0], "'", `'\''`) + "'"
	s := "If it is still on disk, the next backup adds it again unless you run: resticle exclude " + quoted
	if cfg.IncludeMode() {
		s += "\n  (if includes.txt lists it by name, also run: resticle include --remove " + quoted + ")"
	}
	return s
}

func rmLimitations(cfg *config.Config, paths []string, allHosts bool) string {
	lines := []string{
		"Limitations:",
		"  - This cannot be undone.",
		"  - A folder is removed with everything in it.",
		"  - Names are taken literally: a * in quotes matches only a * in a name. Without",
		"    quotes your shell expands it first, to the files that are on disk now.",
		"  - " + strings.ReplaceAll(stopItReturning(cfg, paths), "\n  ", "\n    "),
		"  - Space is freed only for data nothing else uses, and restic may keep a little",
		"    unused data rather than upload it again.",
		"  - The repository is locked while this runs; pruning a remote one can be slow.",
		"  - Append-only or object-locked storage will refuse.",
		"  - Changed snapshots get new IDs.",
	}
	if !allHosts {
		lines = append(lines, "  - Only snapshots from host "+cfg.Hostname+" are changed (--all-hosts for every host).")
	}
	return strings.Join(lines, "\n") + "\n"
}
