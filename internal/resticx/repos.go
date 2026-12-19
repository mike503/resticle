package resticx

import (
	"fmt"
	"os"

	"github.com/mike503/resticle/internal/config"
	"github.com/mike503/resticle/internal/output"
)

// RepoCmdOptions controls a simple per-repo restic command (unlock, snapshots).
type RepoCmdOptions struct {
	Repo       string
	Mode       output.Mode
	ExtraArgs  []string
	ResticJSON bool // pass --json to restic (snapshots yes; unlock no)
}

type repoCmdEvent struct {
	Event    string `json:"event"`
	Command  string `json:"command,omitempty"`
	Repo     string `json:"repo,omitempty"`
	Location string `json:"location,omitempty"`
	ExitCode *int   `json:"exit_code,omitempty"`
	Error    string `json:"error,omitempty"`
	Failed   int    `json:"failed,omitempty"`
	OK       int    `json:"ok,omitempty"`
	Total    int    `json:"total,omitempty"`
}

// RunOnRepos runs `restic <verb> [extra…]` once per selected repository.
func RunOnRepos(cfg *config.Config, verb string, opt RepoCmdOptions) int {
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

	var codes []int
	var failed, ok int
	for _, name := range names {
		repo := cfg.Repositories[name]
		if opt.Mode.IsJSON() {
			_ = output.Encode(repoCmdEvent{
				Event:    "repo_start",
				Command:  verb,
				Repo:     name,
				Location: repo.Location,
			})
		} else {
			fmt.Fprintf(os.Stderr, "resticle: %s repo=%s location=%s\n", verb, name, repo.Location)
		}

		env, err := EnvForRepo(repo)
		if err != nil {
			code := 1
			emitRepoCmdDone(opt.Mode, verb, name, repo.Location, &code, err.Error())
			codes = append(codes, 1)
			failed++
			continue
		}

		args := []string{verb}
		if opt.Mode.IsJSON() && opt.ResticJSON {
			args = append(args, "--json")
		}
		args = append(args, opt.ExtraArgs...)

		var code int
		if opt.Mode.IsJSON() {
			code, err = RunJSON(bin, env, name, args...)
		} else {
			code, err = Run(bin, env, args...)
		}
		if err != nil {
			c := 1
			emitRepoCmdDone(opt.Mode, verb, name, repo.Location, &c, err.Error())
			codes = append(codes, 1)
			failed++
			continue
		}
		emitRepoCmdDone(opt.Mode, verb, name, repo.Location, &code, "")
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
		_ = output.Encode(repoCmdEvent{
			Event:   "summary",
			Command: verb,
			Failed:  failed,
			OK:      ok,
			Total:   len(names),
		})
	}
	return CombineExit(codes...)
}

func emitRepoCmdDone(mode output.Mode, verb, name, location string, code *int, errMsg string) {
	if mode.IsJSON() {
		_ = output.Encode(repoCmdEvent{
			Event:    "repo_done",
			Command:  verb,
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
