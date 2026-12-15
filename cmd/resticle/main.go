package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mike503/resticle/internal/excludefile"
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
	fileFlag := ""
	checkPath := ""
	showVersion := false
	showHelp := false

	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			showHelp = true
		case a == "-V" || a == "--version":
			showVersion = true
		case a == "-f" || a == "--file":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: -f requires a path")
				return 1
			}
			i++
			fileFlag = args[i]
		case a == "-c" || a == "--check":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: -c requires a path")
				return 1
			}
			i++
			checkPath = args[i]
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

	filePath, err := resolveExcludeFile(fileFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "resticle: %v\n", err)
		return 1
	}

	if checkPath != "" {
		return runCheck(filePath, checkPath)
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "resticle: %v\n", err)
		return 1
	}

	doc, err := excludefile.Open(filePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "resticle: %v\n", err)
		return 1
	}
	if doc.Created {
		fmt.Fprintf(os.Stderr, "created %s (mode 0600)\n", doc.Path)
	}

	readOnly := !doc.Writable
	if readOnly {
		fmt.Fprintf(os.Stderr, "browsing in read-only mode (%s not writable)\n", doc.Path)
	}

	lock, readOnly := acquireLock(doc, readOnly)

	res, err := tui.Run(tui.Config{
		RootPath: absRoot,
		Doc:      doc,
		ReadOnly: readOnly,
		Lock:     lock,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "resticle: %v\n", err)
		return 1
	}
	if res.Saved {
		fmt.Fprintf(os.Stderr, "wrote %s\n", res.WroteTo)
	}
	return 0
}

func resolveExcludeFile(fileFlag string) (string, error) {
	if fileFlag != "" {
		return filepath.Abs(fileFlag)
	}
	return excludefile.DefaultPath()
}

type checkMetaJSON struct {
	ExcludeFile  string `json:"exclude_file"`
	PatternCount int    `json:"pattern_count"`
	FileExists   bool   `json:"exclude_file_exists"`
}

type checkJSON struct {
	Path    string        `json:"path"`
	Result  string        `json:"result"` // "include" or "exclude"
	HitPath string        `json:"hit_path,omitempty"`
	Pattern string        `json:"pattern,omitempty"`
	Meta    checkMetaJSON `json:"meta"`
}

func runCheck(excludeFile, target string) int {
	abs, err := filepath.Abs(target)
	if err != nil {
		fmt.Fprintf(os.Stderr, "resticle: %v\n", err)
		return 1
	}

	out := checkJSON{
		Path:   abs,
		Result: "include",
		Meta: checkMetaJSON{
			ExcludeFile: excludeFile,
			FileExists:  false,
		},
	}

	doc, err := excludefile.OpenRead(excludeFile)
	if err != nil {
		if os.IsNotExist(err) {
			return writeCheckJSON(out, 0)
		}
		fmt.Fprintf(os.Stderr, "resticle: %v\n", err)
		return 1
	}
	patterns := doc.Patterns()
	out.Meta = checkMetaJSON{
		ExcludeFile:  doc.Path,
		PatternCount: len(patterns),
		FileExists:   true,
	}

	r := pattern.Check(pattern.NewMatcher(patterns), abs)
	if r.Excluded {
		out.Result = "exclude"
		out.HitPath = r.HitPath
		out.Pattern = r.Pattern
		return writeCheckJSON(out, 2)
	}
	return writeCheckJSON(out, 0)
}

func writeCheckJSON(out checkJSON, code int) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(out); err != nil {
		fmt.Fprintf(os.Stderr, "resticle: %v\n", err)
		return 1
	}
	return code
}

func acquireLock(doc *excludefile.Doc, readOnly bool) (*excludefile.Lock, bool) {
	if readOnly {
		return nil, true
	}
	lock, info, err := excludefile.TryAcquire(doc.Path)
	if err == nil {
		return lock, false
	}
	if err != excludefile.ErrLocked {
		fmt.Fprintf(os.Stderr, "resticle: lock %v — browsing read-only\n", err)
		return nil, true
	}
	if !offerBreakLock(info) {
		fmt.Fprintln(os.Stderr, "browsing in read-only mode (lock not broken)")
		return nil, true
	}
	lock, err = excludefile.Break(doc.Path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "resticle: break lock: %v\n", err)
		fmt.Fprintln(os.Stderr, "browsing in read-only mode")
		return nil, true
	}
	return lock, false
}

func offerBreakLock(info *excludefile.LockInfo) bool {
	fmt.Fprintln(os.Stderr, "Exclude file is locked by another resticle (or a crashed session).")
	if info != nil {
		fmt.Fprintf(os.Stderr, "  lock: %s\n", info.Path)
		if info.PID != 0 {
			fmt.Fprintf(os.Stderr, "  pid:  %d", info.PID)
			if info.Stale {
				fmt.Fprint(os.Stderr, " (not running — stale?)")
			}
			fmt.Fprintln(os.Stderr)
		}
		if info.Host != "" {
			fmt.Fprintf(os.Stderr, "  host: %s\n", info.Host)
		}
		if info.User != "" {
			fmt.Fprintf(os.Stderr, "  user: %s\n", info.User)
		}
		if !info.Started.IsZero() {
			fmt.Fprintf(os.Stderr, "  since: %s\n", info.Started.Local().Format(time.RFC1123))
		}
	}
	fmt.Fprint(os.Stderr, "Break lock and edit anyway? [y/N] ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	line = strings.TrimSpace(strings.ToLower(line))
	return line == "y" || line == "yes"
}

func printHelp() {
	def, _ := excludefile.DefaultPath()
	fmt.Fprintf(os.Stdout, `resticle — interactive UI over a restic exclude file

Usage:
  resticle [flags] [root]
  resticle -c PATH

One exclude file is both the pattern source and the save target. Glob lines
(nobackup, *.log, …) are applied everywhere as [#]. Absolute paths under the
explored root sync with checkboxes; other lines are left untouched on save.

Flags:
  -f, --file PATH    exclude file (default: $RESTICLE_FILE or
                     ~/.config/resticle/excludes.txt)
  -c, --check PATH   JSON on stdout with result "include"|"exclude"
                     (exit 0 = include, 2 = exclude, 1 = error)
  -V, --version      print versions
  -h, --help         show this help

Environment:
  RESTICLE_FILE      default exclude file path

Keys:
  ↑/↓ j/k     move
  →/enter     open directory
  ←/h         parent
  space       toggle include/exclude
  i / x       force include / exclude
  S           sort name/size
  w           merge-save and quit
  q           quit without saving

Examples:
  resticle /home/mike
  resticle -c /home/mike/.config/kopia-warm/config
  resticle -f ~/backup/excludes.txt -c ~/.cache/foo
  RESTICLE_FILE=/etc/restic/excludes.txt resticle /

Default file:
  %s
`, def)
}
