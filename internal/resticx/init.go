package resticx

import (
	"fmt"
	"os"

	"github.com/mike503/resticle/internal/config"
	"github.com/mike503/resticle/internal/output"
)

// InitOptions controls repository initialization.
type InitOptions struct {
	Repo   string // empty = all repositories
	DryRun bool
	Mode   output.Mode
}

type initEvent struct {
	Event    string `json:"event"`
	Repo     string `json:"repo,omitempty"`
	Location string `json:"location,omitempty"`
	DryRun   bool   `json:"dry_run,omitempty"`
	ExitCode *int   `json:"exit_code,omitempty"`
	Error    string `json:"error,omitempty"`
	Failed   int    `json:"failed,omitempty"`
	OK       int    `json:"ok,omitempty"`
	Total    int    `json:"total,omitempty"`
	Skipped  bool   `json:"skipped,omitempty"`
}

// Init runs `restic init` once per selected repository using config credentials.
func Init(cfg *config.Config, opt InitOptions) int {
	if len(cfg.Repositories) == 0 {
		return fail(opt.Mode, "no repositories configured")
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
			_ = output.Encode(initEvent{
				Event:    "repo_start",
				Repo:     name,
				Location: repo.Location,
				DryRun:   opt.DryRun,
			})
		} else {
			fmt.Fprintf(os.Stderr, "resticle: init repo=%s location=%s dry_run=%v\n",
				name, repo.Location, opt.DryRun)
		}

		if opt.DryRun {
			if opt.Mode.IsJSON() {
				_ = output.Encode(initEvent{
					Event:    "repo_done",
					Repo:     name,
					Location: repo.Location,
					DryRun:   true,
					Skipped:  true,
				})
			} else {
				fmt.Fprintf(os.Stderr, "resticle: would run: %s init  (RESTIC_REPOSITORY=%s)\n", bin, repo.Location)
			}
			ok++
			codes = append(codes, 0)
			continue
		}

		env, err := EnvForRepo(repo)
		if err != nil {
			code := 1
			emitInitDone(opt.Mode, name, repo.Location, &code, err.Error())
			codes = append(codes, 1)
			failed++
			continue
		}

		args := []string{"init"}
		if opt.Mode.IsJSON() {
			args = append(args, "--json")
		}

		var code int
		if opt.Mode.IsJSON() {
			code, err = RunJSON(bin, env, name, args...)
		} else {
			if opt.Mode == output.Plain {
				fmt.Fprintf(os.Stderr, "resticle: exec %s %v\n", bin, args)
			}
			code, err = Run(bin, env, args...)
		}
		if err != nil {
			c := 1
			emitInitDone(opt.Mode, name, repo.Location, &c, err.Error())
			codes = append(codes, 1)
			failed++
			continue
		}
		emitInitDone(opt.Mode, name, repo.Location, &code, "")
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
		_ = output.Encode(initEvent{
			Event:  "summary",
			Failed: failed,
			OK:     ok,
			Total:  len(names),
			DryRun: opt.DryRun,
		})
	}

	return CombineExit(codes...)
}

func emitInitDone(mode output.Mode, name, location string, code *int, errMsg string) {
	if mode.IsJSON() {
		_ = output.Encode(initEvent{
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
