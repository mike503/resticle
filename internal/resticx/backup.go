package resticx

import (
	"fmt"
	"os"

	"github.com/mike503/resticle/internal/config"
	"github.com/mike503/resticle/internal/includefile"
	"github.com/mike503/resticle/internal/output"
)

// BackupOptions controls a backup run.
type BackupOptions struct {
	Repo      string // empty = all repositories
	DryRun    bool
	ListFiles bool // restic lists every file it looks at
	Verbose   bool
	Mode      output.Mode
}

type backupEvent struct {
	Event    string   `json:"event"`
	Repo     string   `json:"repo,omitempty"`
	Location string   `json:"location,omitempty"`
	Sources  []string `json:"sources,omitempty"`
	Include  string   `json:"include_file,omitempty"`
	DryRun   bool     `json:"dry_run,omitempty"`
	Host     string   `json:"host,omitempty"`
	ExitCode *int     `json:"exit_code,omitempty"`
	Error    string   `json:"error,omitempty"`
	Failed   int      `json:"failed,omitempty"`
	OK       int      `json:"ok,omitempty"`
	Total    int      `json:"total,omitempty"`
}

// Backup runs restic backup once per selected repository with all sources.
func Backup(cfg *config.Config, opt BackupOptions) int {
	// what is backed up: sources, or the include file.
	var targets []string
	if cfg.IncludeMode() {
		if err := checkIncludes(cfg.Include.File); err != nil {
			return fail(opt.Mode, err.Error())
		}
		// Wildcards change the path set between runs, so restic's default
		// host+paths grouping would lose the parent snapshot.
		targets = []string{"--files-from", cfg.Include.File}
	} else if len(cfg.Sources) == 0 {
		return fail(opt.Mode, "no sources configured")
	}
	if len(cfg.Repositories) == 0 {
		return fail(opt.Mode, "no repositories configured")
	}

	if !opt.DryRun {
		if err := MaybeSelfUpdate(cfg); err != nil {
			output.Warnf("resticle: self-update skipped: %v (set restic.auto_update: false to disable this warning)\n", err)
		}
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

	var failed, ok int
	var codes []int
	for _, name := range names {
		repo := cfg.Repositories[name]
		if opt.Mode.IsJSON() {
			_ = output.Encode(backupEvent{
				Event:    "repo_start",
				Repo:     name,
				Location: repo.Location,
				Sources:  cfg.Sources,
				Include:  includeFile(cfg),
				DryRun:   opt.DryRun,
				Host:     cfg.Hostname,
			})
		} else {
			what := fmt.Sprintf("sources=%v", cfg.Sources)
			if cfg.IncludeMode() {
				what = "include_file=" + cfg.Include.File
			}
			fmt.Fprintf(os.Stderr, "resticle: backup repo=%s location=%s %s dry_run=%v\n",
				name, repo.Location, what, opt.DryRun)
		}

		env, err := EnvForRepo(repo)
		if err != nil {
			code := 1
			emitRepoDone(opt.Mode, name, repo.Location, &code, err.Error())
			codes = append(codes, 1)
			failed++
			continue
		}

		args := []string{"backup"}
		if opt.DryRun {
			args = append(args, "--dry-run")
		}
		if opt.ListFiles {
			args = append(args, "--verbose=2")
		}
		if opt.Mode.IsJSON() {
			args = append(args, "--json")
		}
		if cfg.Hostname != "" {
			args = append(args, "--host", cfg.Hostname)
		}
		if _, err := os.Stat(cfg.ExcludeFile()); err == nil {
			args = append(args, "--exclude-file", cfg.ExcludeFile())
		} else if !opt.Mode.IsJSON() {
			fmt.Fprintf(os.Stderr, "resticle: warning: exclude file missing (%s)\n", cfg.ExcludeFile())
		}
		if cfg.ExcludeCachesEnabled() {
			args = append(args, "--exclude-caches")
		}
		for _, name := range cfg.MarkersNames() {
			args = append(args, "--exclude-if-present", name)
		}
		if cfg.IncludeMode() {
			// Before extra_args so a --group-by there wins.
			args = append(args, "--group-by=host")
		}
		args = append(args, cfg.Backup.ExtraArgs...)
		if cfg.IncludeMode() {
			args = append(args, targets...)
		} else {
			args = append(args, cfg.Sources...)
		}

		if !opt.Mode.IsJSON() && (opt.Verbose || opt.DryRun) {
			fmt.Fprintf(os.Stderr, "resticle: exec %s %v\n", bin, redactArgs(args))
		}

		var code int
		if opt.Mode.IsJSON() {
			code, err = RunJSON(bin, env, name, args...)
		} else {
			code, err = Run(bin, env, args...)
		}
		if err != nil {
			c := 1
			emitRepoDone(opt.Mode, name, repo.Location, &c, err.Error())
			codes = append(codes, 1)
			failed++
			continue
		}
		emitRepoDone(opt.Mode, name, repo.Location, &code, "")
		codes = append(codes, code)
		if code != 0 {
			if !opt.Mode.IsJSON() {
				fmt.Fprintf(os.Stderr, "resticle: repo %s: restic exited %d\n", name, code)
			}
			failed++
		} else {
			ok++
		}
	}

	if opt.Mode.IsJSON() {
		_ = output.Encode(backupEvent{
			Event:  "summary",
			Failed: failed,
			OK:     ok,
			Total:  len(names),
			DryRun: opt.DryRun,
		})
	}

	return CombineExit(codes...)
}

func includeFile(cfg *config.Config) string {
	if cfg.IncludeMode() {
		return cfg.Include.File
	}
	return ""
}

// checkIncludes rejects a missing, empty or matchless include file before any
// repository is touched. restic itself reports individual lines that match nothing.
func checkIncludes(path string) error {
	doc, err := includefile.Load(path)
	if err != nil {
		return fmt.Errorf("include file: %w", err)
	}
	if len(doc.Entries()) == 0 {
		return fmt.Errorf("no includes configured in %s", path)
	}
	if len(doc.Targets()) == 0 {
		return fmt.Errorf("nothing listed in %s exists", path)
	}
	return nil
}

func emitRepoDone(mode output.Mode, name, location string, code *int, errMsg string) {
	if mode.IsJSON() {
		_ = output.Encode(backupEvent{
			Event:    "repo_done",
			Repo:     name,
			Location: location,
			ExitCode: code,
			Error:    errMsg,
		})
		return
	}
	if errMsg != "" {
		fmt.Fprintf(os.Stderr, "resticle: repo %s: %s\n", name, errMsg)
	}
}

func fail(mode output.Mode, msg string) int {
	if mode.IsJSON() {
		_ = output.Encode(map[string]any{
			"event":  "error",
			"error":  msg,
			"result": "error",
		})
	} else {
		fmt.Fprintf(os.Stderr, "resticle: %s\n", msg)
	}
	return 1
}

func redactArgs(args []string) []string {
	out := make([]string, len(args))
	copy(out, args)
	return out
}
