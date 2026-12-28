package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mike503/resticle/internal/output"
	"github.com/mike503/resticle/internal/selfupdate"
)

func cmdSelfUpdate(mode output.Mode, args []string) int {
	dryRun := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			fmt.Print(selfUpdateHelp())
			return 0
		case a == "-n" || a == "--dry-run":
			dryRun = true
		case a == "--output" && i+1 < len(args):
			i++
			mode = output.Resolve(args[i], "")
		case strings.HasPrefix(a, "--output="):
			mode = output.Resolve(strings.TrimPrefix(a, "--output="), "")
		default:
			fmt.Fprintf(os.Stderr, "resticle self-update: unexpected argument %s\n", a)
			return 1
		}
	}

	if os.Getenv("RESTICLE_CONTAINER") != "" {
		return cmdErr(mode, "self-update: this is the container image; pull a newer image and recreate the container")
	}
	if _, ok := selfupdate.Parse(Version); !ok {
		return cmdErr(mode, fmt.Sprintf("self-update: %s is not a release build; download one from %s", Version, selfupdate.Releases))
	}

	u := selfupdate.New()
	latest, err := u.Latest()
	if err != nil {
		return cmdErr(mode, "self-update: "+err.Error())
	}
	available := selfupdate.Newer(latest, Version)
	updated := false
	if available && !dryRun {
		exe, err := os.Executable()
		if err == nil {
			exe, err = filepath.EvalSymlinks(exe)
		}
		if err == nil {
			err = u.Install(latest, exe)
		}
		if err != nil {
			return cmdErr(mode, "self-update: "+err.Error())
		}
		updated = true
	}

	if mode.IsJSON() {
		_ = output.Encode(map[string]any{
			"command": "self-update",
			"current": Version,
			"latest":  latest,
			"updated": updated,
		})
		return 0
	}
	switch {
	case updated:
		fmt.Printf("updated %s -> %s\n", Version, latest)
	case available:
		fmt.Printf("%s is available (this is %s)\n", latest, Version)
	default:
		fmt.Printf("up to date (%s)\n", Version)
	}
	return 0
}

func selfUpdateHelp() string {
	return `resticle self-update — replace this binary with the latest GitHub release

Usage:
  resticle self-update [flags]

Downloads the release for this OS and CPU, checks its sha256 and replaces the
running binary. It needs write access to the binary's folder. It never runs on
its own, and does not update restic.

Flags:
  -n, --dry-run       only say whether a newer release exists
  --output plain|json output format
`
}
