package resticx

import (
	"fmt"
	"os"

	"github.com/mike503/resticle/internal/config"
)

// BackupOptions controls a backup run.
type BackupOptions struct {
	Repo    string // empty = all repositories
	DryRun  bool
	Verbose bool
}

// Backup runs restic backup once per selected repository with all sources.
func Backup(cfg *config.Config, opt BackupOptions) int {
	if len(cfg.Sources) == 0 {
		fmt.Fprintln(os.Stderr, "resticle: no sources configured")
		return 1
	}
	if len(cfg.Repositories) == 0 {
		fmt.Fprintln(os.Stderr, "resticle: no repositories configured")
		return 1
	}

	if !opt.DryRun {
		if err := MaybeSelfUpdate(cfg); err != nil {
			fmt.Fprintf(os.Stderr, "resticle: self-update skipped: %v\n", err)
		}
	}

	bin, err := Lookup(cfg.ResticBinary())
	if err != nil {
		fmt.Fprintf(os.Stderr, "resticle: restic not found: %v\n", err)
		return 1
	}

	names := cfg.RepoNames()
	if opt.Repo != "" {
		if _, err := cfg.Repo(opt.Repo); err != nil {
			fmt.Fprintf(os.Stderr, "resticle: %v\n", err)
			return 1
		}
		names = []string{opt.Repo}
	}

	var failed int
	for _, name := range names {
		repo := cfg.Repositories[name]
		fmt.Fprintf(os.Stderr, "resticle: backup repo=%s location=%s sources=%v dry_run=%v\n",
			name, repo.Location, cfg.Sources, opt.DryRun)

		env, err := EnvForRepo(repo)
		if err != nil {
			fmt.Fprintf(os.Stderr, "resticle: repo %s: %v\n", name, err)
			failed++
			continue
		}

		args := []string{"backup"}
		if opt.DryRun {
			args = append(args, "--dry-run")
		}
		if cfg.Hostname != "" {
			args = append(args, "--host", cfg.Hostname)
		}
		if _, err := os.Stat(cfg.ExcludeFile); err == nil {
			args = append(args, "--exclude-file", cfg.ExcludeFile)
		} else {
			fmt.Fprintf(os.Stderr, "resticle: warning: exclude file missing (%s)\n", cfg.ExcludeFile)
		}
		args = append(args, cfg.Backup.ExtraArgs...)
		args = append(args, cfg.Sources...)

		if opt.Verbose || opt.DryRun {
			fmt.Fprintf(os.Stderr, "resticle: exec %s %v\n", bin, redactArgs(args))
		}

		code, err := Run(bin, env, args...)
		if err != nil {
			fmt.Fprintf(os.Stderr, "resticle: repo %s: %v\n", name, err)
			failed++
			continue
		}
		if code != 0 {
			fmt.Fprintf(os.Stderr, "resticle: repo %s: restic exited %d\n", name, code)
			failed++
		}
	}

	if failed > 0 {
		return 1
	}
	return 0
}

func redactArgs(args []string) []string {
	// Nothing secret on argv by design; return a copy for logging.
	out := make([]string, len(args))
	copy(out, args)
	return out
}
