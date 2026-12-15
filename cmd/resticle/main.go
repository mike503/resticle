package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/mike503/resticle/internal/pattern"
	"github.com/mike503/resticle/internal/tui"
)

// Version is overridden at link time via -ldflags.
var Version = "0.1.0-dev"

// VerifiedRestic is the restic build this tool was last checked against.
const VerifiedRestic = "0.20.0"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	root := "."
	outPath := ""
	var excludeFiles []string
	var excludes []string
	showVersion := false
	showHelp := false

	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			showHelp = true
		case a == "-V" || a == "--version":
			showVersion = true
		case a == "-o" || a == "--output":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: -o requires a path")
				return 1
			}
			i++
			outPath = args[i]
		case a == "-e" || a == "--exclude-file":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: -e requires a path")
				return 1
			}
			i++
			excludeFiles = append(excludeFiles, args[i])
		case a == "--exclude":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: --exclude requires a pattern")
				return 1
			}
			i++
			excludes = append(excludes, args[i])
		case a == "--":
			if i+1 < len(args) {
				root = args[i+1]
			}
			i = len(args)
		case len(a) > 0 && a[0] == '-':
			fmt.Fprintf(os.Stderr, "resticle: unknown flag %s\n", a)
			return 1
		default:
			root = a
		}
	}

	if showHelp {
		printHelp()
		return 0
	}
	if showVersion {
		fmt.Printf("resticle %s (verified against restic %s)\n", Version, VerifiedRestic)
		return 0
	}

	abs, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "resticle: %v\n", err)
		return 1
	}

	basePatterns, err := pattern.LoadExcludeFiles(excludeFiles)
	if err != nil {
		fmt.Fprintf(os.Stderr, "resticle: %v\n", err)
		return 1
	}
	basePatterns = append(basePatterns, excludes...)

	res, err := tui.Run(tui.Config{
		RootPath:     abs,
		OutputPath:   outPath,
		BasePatterns: basePatterns,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "resticle: %v\n", err)
		return 1
	}

	if res.Aborted && !res.Saved {
		return 0
	}

	if res.Saved {
		if res.WroteTo != "" {
			fmt.Fprintf(os.Stderr, "wrote %s (%s)\n", res.WroteTo, pattern.WriteSummary(res.Patterns))
		} else {
			fmt.Fprint(os.Stdout, pattern.FormatExcludeFile(res.Patterns))
		}
	}
	return 0
}

func printHelp() {
	fmt.Fprintf(os.Stdout, `resticle — interactive restic exclude-scope explorer

Usage:
  resticle [flags] [root]

Explore a directory tree with Arq-style tri-state checkboxes and write a
restic --exclude-file from the selection. Everything starts included
(fail toward backing up). Uncheck paths to exclude them.

Base/global patterns (--exclude-file / --exclude) are applied everywhere,
same rules as restic: unanchored names match a full path component at any
depth, so "nobackup" excludes …/nobackup and its contents. Those nodes show
as [#] and are not written into the manual output file.

Flags:
  -e, --exclude-file PATH   restic exclude file (repeatable; never written)
      --exclude PATTERN     one restic exclude pattern (repeatable)
  -o, --output PATH         write manual exclude patterns to PATH (keeps .prev)
  -V, --version             print resticle and verified restic versions
  -h, --help                show this help

Keys:
  ↑/↓ or j/k     move
  →/enter/l      open directory
  ←/h/backspace  parent directory
  space          toggle include/exclude
  i / x          force include / exclude
  S              toggle sort (name / size)
  w              write excludes and quit
  q              quit without writing

Examples:
  resticle -e excludes.txt /home/mike
  resticle -e excludes.txt --exclude '*.log' -o manual.exclude /
  resticle --version
`)
}
