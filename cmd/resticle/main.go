package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mike503/resticle/internal/config"
	"github.com/mike503/resticle/internal/excludefile"
	"github.com/mike503/resticle/internal/output"
	"github.com/mike503/resticle/internal/pattern"
	"github.com/mike503/resticle/internal/resticx"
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
	if len(args) == 0 {
		printHelp()
		return 0
	}

	// Collect all leading global flags first so `resticle -V --output json` works.
	configFlag := ""
	cliOutput := "" // "json" | "plain" | ""
	wantHelp := false
	wantVersion := false
	i := 0
	for i < len(args) {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			wantHelp = true
			i++
		case a == "-V" || a == "--version":
			wantVersion = true
			i++
		case a == "--json":
			return rejectDeprecatedOutput("--json", "json")
		case a == "--plain":
			return rejectDeprecatedOutput("--plain", "plain")
		case a == "--output":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: --output requires plain|json")
				return 1
			}
			i++
			cliOutput = args[i]
			if !output.Valid(cliOutput) {
				fmt.Fprintf(os.Stderr, "resticle: invalid --output %q (want plain|json)\n", cliOutput)
				return 1
			}
			i++
		case strings.HasPrefix(a, "--output="):
			cliOutput = strings.TrimPrefix(a, "--output=")
			if !output.Valid(cliOutput) {
				fmt.Fprintf(os.Stderr, "resticle: invalid --output %q (want plain|json)\n", cliOutput)
				return 1
			}
			i++
		case a == "--config":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: --config requires a path")
				return 1
			}
			i++
			configFlag = args[i]
			i++
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(os.Stderr, "resticle: unknown global flag %s\n", a)
			return 1
		default:
			goto haveCmd
		}
	}
haveCmd:
	mode := resolveMode(cliOutput, configFlag)
	if wantHelp {
		printHelp()
		return 0
	}
	if wantVersion {
		return printVersion(mode)
	}
	if i >= len(args) {
		printHelp()
		return 0
	}

	cmd := args[i]
	rest := args[i+1:]
	switch cmd {
	case "excludes":
		return cmdExcludes(configFlag, mode, rest)
	case "exclude":
		return cmdExclude(configFlag, mode, rest)
	case "check":
		return cmdCheck(configFlag, mode, rest)
	case "backup":
		return cmdBackup(configFlag, mode, rest)
	case "init":
		return cmdInit(configFlag, mode, rest)
	case "unlock":
		return cmdUnlock(configFlag, mode, rest)
	case "snapshots":
		return cmdSnapshots(configFlag, mode, rest)
	case "config":
		return cmdConfig(configFlag, mode, rest)
	case "help":
		printHelp()
		return 0
	default:
		if strings.HasPrefix(cmd, "/") || cmd == "." || strings.HasPrefix(cmd, "./") {
			return cmdExcludes(configFlag, mode, args[i:])
		}
		fmt.Fprintf(os.Stderr, "resticle: unknown command %q\n", cmd)
		printHelp()
		return 1
	}
}

func resolveMode(cliForce, configFlag string) output.Mode {
	cfgOut := ""
	if cfg, err := loadConfigOptional(configFlag); err == nil && cfg != nil {
		cfgOut = cfg.Output
	}
	return output.Resolve(cliForce, cfgOut)
}

func loadConfigOptional(configFlag string) (*config.Config, error) {
	path := configFlag
	if path == "" {
		var err error
		path, err = config.DefaultPath()
		if err != nil {
			return nil, err
		}
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, nil
	}
	return config.Load(path)
}

func loadConfigRequired(configFlag string) (*config.Config, error) {
	return config.Load(configFlag)
}

func printVersion(mode output.Mode) int {
	if mode.IsJSON() {
		_ = output.Encode(map[string]string{
			"resticle":        Version,
			"restic_verified": VerifiedRestic,
		})
		return 0
	}
	fmt.Printf("resticle %s (verified against restic %s)\n", Version, VerifiedRestic)
	return 0
}

func cmdExcludes(configFlag string, mode output.Mode, args []string) int {
	root := "."
	fileFlag := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			fmt.Print(excludesHelp())
			return 0
		case a == "-f" || a == "--file":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: -f requires a path")
				return 1
			}
			i++
			fileFlag = args[i]
		case a == "--json":
			return rejectDeprecatedOutput("--json", "json")
		case a == "--plain":
			return rejectDeprecatedOutput("--plain", "plain")
		case a == "--output":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: --output requires plain|json")
				return 1
			}
			i++
			mode = output.Resolve(args[i], "")
		case strings.HasPrefix(a, "--output="):
			mode = output.Resolve(strings.TrimPrefix(a, "--output="), "")
		case len(a) > 0 && a[0] == '-':
			fmt.Fprintf(os.Stderr, "resticle excludes: unknown flag %s\n", a)
			return 1
		default:
			root = a
		}
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return cmdErr(mode, err.Error())
	}

	filePath, err := resolveExcludeFile(configFlag, fileFlag)
	if err != nil {
		return cmdErr(mode, err.Error())
	}

	doc, err := excludefile.Open(filePath)
	if err != nil {
		return cmdErr(mode, err.Error())
	}
	if doc.Created && !mode.IsJSON() {
		fmt.Fprintf(os.Stderr, "created %s (mode 0600)\n", doc.Path)
	}

	readOnly := !doc.Writable
	if readOnly && !mode.IsJSON() {
		fmt.Fprintf(os.Stderr, "browsing in read-only mode (%s not writable)\n", doc.Path)
	}
	lock, readOnly := acquireLock(doc, readOnly)

	res, err := tui.Run(tui.Config{
		RootPath: absRoot,
		Doc:      doc,
		ReadOnly: readOnly,
		Lock:     lock,
		Markers:  resolveMarkers(configFlag),
	})
	if err != nil {
		return cmdErr(mode, err.Error())
	}

	if mode.IsJSON() {
		_ = output.Encode(map[string]any{
			"command":   "excludes",
			"root":      absRoot,
			"saved":     res.Saved,
			"aborted":   res.Aborted,
			"wrote_to":  res.WroteTo,
			"read_only": readOnly,
			"meta": map[string]any{
				"exclude_file": doc.Path,
				"created":      doc.Created,
			},
		})
		return 0
	}
	if res.Saved {
		fmt.Fprintf(os.Stderr, "wrote %s\n", res.WroteTo)
	}
	return 0
}

func cmdCheck(configFlag string, mode output.Mode, args []string) int {
	checkPath := ""
	fileFlag := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			fmt.Print(checkHelp())
			return 0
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
		case a == "--json":
			return rejectDeprecatedOutput("--json", "json")
		case a == "--plain":
			return rejectDeprecatedOutput("--plain", "plain")
		case a == "--output":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: --output requires plain|json")
				return 1
			}
			i++
			mode = output.Resolve(args[i], "")
		case strings.HasPrefix(a, "--output="):
			mode = output.Resolve(strings.TrimPrefix(a, "--output="), "")
		case len(a) > 0 && a[0] == '-':
			fmt.Fprintf(os.Stderr, "resticle check: unknown flag %s\n", a)
			return 1
		default:
			if checkPath == "" {
				checkPath = a
			} else {
				fmt.Fprintf(os.Stderr, "resticle check: unexpected argument %s\n", a)
				return 1
			}
		}
	}
	if checkPath == "" {
		return cmdErr(mode, "check: path required (resticle check -c PATH)")
	}

	filePath, err := resolveExcludeFile(configFlag, fileFlag)
	if err != nil {
		return cmdErr(mode, err.Error())
	}
	return runCheck(mode, filePath, checkPath, resolveMarkers(configFlag))
}

func cmdExclude(configFlag string, mode output.Mode, args []string) int {
	fileFlag := ""
	remove := false
	include := false
	var paths []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			fmt.Print(excludeHelp())
			return 0
		case a == "-f" || a == "--file":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: -f requires a path")
				return 1
			}
			i++
			fileFlag = args[i]
		case a == "--remove":
			remove = true
		case a == "--include":
			include = true
		case a == "--json":
			return rejectDeprecatedOutput("--json", "json")
		case a == "--plain":
			return rejectDeprecatedOutput("--plain", "plain")
		case a == "--output":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: --output requires plain|json")
				return 1
			}
			i++
			mode = output.Resolve(args[i], "")
		case strings.HasPrefix(a, "--output="):
			mode = output.Resolve(strings.TrimPrefix(a, "--output="), "")
		case len(a) > 0 && a[0] == '-':
			fmt.Fprintf(os.Stderr, "resticle exclude: unknown flag %s\n", a)
			return 1
		default:
			paths = append(paths, a)
		}
	}
	if remove && include {
		return cmdErr(mode, "exclude: --remove and --include cannot be combined")
	}
	if len(paths) == 0 {
		return cmdErr(mode, "exclude: path required (resticle exclude PATH)")
	}

	filePath, err := resolveExcludeFile(configFlag, fileFlag)
	if err != nil {
		return cmdErr(mode, err.Error())
	}
	doc, err := excludefile.Open(filePath)
	if err != nil {
		return cmdErr(mode, err.Error())
	}
	if !doc.Writable {
		return cmdErr(mode, fmt.Sprintf("%s: not writable", doc.Path))
	}
	lock, info, err := excludefile.TryAcquire(doc.Path)
	if err != nil {
		if err == excludefile.ErrLocked {
			msg := fmt.Sprintf("exclude file is locked (%s)", excludefile.LockPath(doc.Path))
			if info != nil && info.PID != 0 {
				msg = fmt.Sprintf("%s pid=%d", msg, info.PID)
			}
			return cmdErr(mode, msg)
		}
		return cmdErr(mode, err.Error())
	}
	defer lock.Release()

	type item struct {
		Arg     string `json:"arg"`
		Pattern string `json:"pattern,omitempty"`
		Added   bool   `json:"added,omitempty"`
		Removed bool   `json:"removed,omitempty"`
		Already bool   `json:"already,omitempty"`
		Missing bool   `json:"missing,omitempty"`
	}
	var items []item
	failed := false
	for _, arg := range paths {
		it := item{Arg: arg}
		if remove {
			removed := false
			for _, cand := range excludefile.CandidatesForRemove(arg) {
				ok, err := doc.RemovePattern(cand)
				if err != nil {
					return cmdErr(mode, err.Error())
				}
				if ok {
					removed = true
					it.Pattern = cand
				}
			}
			it.Removed = removed
			it.Missing = !removed
			if !removed {
				failed = true
			}
		} else {
			pat, err := excludefile.PatternFromCLI(arg, include)
			if err != nil {
				return cmdErr(mode, err.Error())
			}
			it.Pattern = pat
			added, err := doc.AddPattern(pat)
			if err != nil {
				return cmdErr(mode, err.Error())
			}
			it.Added = added
			it.Already = !added
		}
		items = append(items, it)
	}

	if mode.IsJSON() {
		_ = output.Encode(map[string]any{
			"command": "exclude",
			"file":    doc.Path,
			"remove":  remove,
			"include": include,
			"items":   items,
		})
		if failed {
			return 1
		}
		return 0
	}
	if doc.Created {
		fmt.Fprintf(os.Stderr, "created %s (mode 0600)\n", doc.Path)
	}
	for _, it := range items {
		switch {
		case it.Added:
			fmt.Printf("added  %s\n", it.Pattern)
		case it.Already:
			fmt.Printf("already  %s\n", it.Pattern)
		case it.Removed:
			fmt.Printf("removed  %s\n", it.Pattern)
		case it.Missing:
			fmt.Fprintf(os.Stderr, "resticle: not in exclude file: %s\n", it.Arg)
		}
	}
	fmt.Fprintf(os.Stderr, "file: %s\n", doc.Path)
	if failed {
		return 1
	}
	return 0
}

func cmdConfig(configFlag string, mode output.Mode, args []string) int {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			fmt.Print(configHelp())
			return 0
		case a == "--json":
			return rejectDeprecatedOutput("--json", "json")
		case a == "--plain":
			return rejectDeprecatedOutput("--plain", "plain")
		case a == "--output":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: --output requires plain|json")
				return 1
			}
			i++
			mode = output.Resolve(args[i], "")
		case strings.HasPrefix(a, "--output="):
			mode = output.Resolve(strings.TrimPrefix(a, "--output="), "")
		default:
			fmt.Fprintf(os.Stderr, "resticle config: unexpected argument %s\n", a)
			return 1
		}
	}
	cfg, err := loadConfigRequired(configFlag)
	if err != nil {
		return cmdErr(mode, err.Error())
	}
	if mode.IsJSON() {
		if err := output.Encode(cfg.Redacted()); err != nil {
			return cmdErr(mode, err.Error())
		}
		return 0
	}
	fmt.Print(cfg.FormatPlain())
	return 0
}

func cmdUnlock(configFlag string, mode output.Mode, args []string) int {
	repo, removeAll, mode, errCode := parseUnlockArgs(mode, args)
	if errCode >= 0 {
		return errCode
	}
	cfg, err := loadConfigRequired(configFlag)
	if err != nil {
		return cmdErr(mode, err.Error())
	}
	var extra []string
	if removeAll {
		extra = append(extra, "--remove-all")
	}
	return resticx.RunOnRepos(cfg, "unlock", resticx.RepoCmdOptions{
		Repo:       repo,
		Mode:       mode,
		ExtraArgs:  extra,
		ResticJSON: false,
	})
}

func cmdSnapshots(configFlag string, mode output.Mode, args []string) int {
	repo, latest, mode, errCode := parseSnapshotsArgs(mode, args)
	if errCode >= 0 {
		return errCode
	}
	cfg, err := loadConfigRequired(configFlag)
	if err != nil {
		return cmdErr(mode, err.Error())
	}
	var extra []string
	if latest != "" {
		extra = append(extra, "--latest", latest)
	}
	return resticx.RunOnRepos(cfg, "snapshots", resticx.RepoCmdOptions{
		Repo:       repo,
		Mode:       mode,
		ExtraArgs:  extra,
		ResticJSON: true,
	})
}

func parseUnlockArgs(mode output.Mode, args []string) (repo string, removeAll bool, outMode output.Mode, errCode int) {
	outMode = mode
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			fmt.Print(unlockHelp())
			return "", false, outMode, 0
		case a == "--repo":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: --repo requires a name")
				return "", false, outMode, 1
			}
			i++
			repo = args[i]
		case a == "--remove-all":
			removeAll = true
		case a == "--json":
			return "", false, outMode, rejectDeprecatedOutput("--json", "json")
		case a == "--plain":
			return "", false, outMode, rejectDeprecatedOutput("--plain", "plain")
		case a == "--output":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: --output requires plain|json")
				return "", false, outMode, 1
			}
			i++
			outMode = output.Resolve(args[i], "")
		case strings.HasPrefix(a, "--output="):
			outMode = output.Resolve(strings.TrimPrefix(a, "--output="), "")
		case len(a) > 0 && a[0] == '-':
			fmt.Fprintf(os.Stderr, "resticle unlock: unknown flag %s\n", a)
			return "", false, outMode, 1
		default:
			fmt.Fprintf(os.Stderr, "resticle unlock: unexpected argument %s\n", a)
			return "", false, outMode, 1
		}
	}
	return repo, removeAll, outMode, -1
}

func parseSnapshotsArgs(mode output.Mode, args []string) (repo, latest string, outMode output.Mode, errCode int) {
	outMode = mode
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			fmt.Print(snapshotsHelp())
			return "", "", outMode, 0
		case a == "--repo":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: --repo requires a name")
				return "", "", outMode, 1
			}
			i++
			repo = args[i]
		case a == "--latest":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: --latest requires a count")
				return "", "", outMode, 1
			}
			i++
			latest = args[i]
		case a == "--json":
			return "", "", outMode, rejectDeprecatedOutput("--json", "json")
		case a == "--plain":
			return "", "", outMode, rejectDeprecatedOutput("--plain", "plain")
		case a == "--output":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: --output requires plain|json")
				return "", "", outMode, 1
			}
			i++
			outMode = output.Resolve(args[i], "")
		case strings.HasPrefix(a, "--output="):
			outMode = output.Resolve(strings.TrimPrefix(a, "--output="), "")
		case len(a) > 0 && a[0] == '-':
			fmt.Fprintf(os.Stderr, "resticle snapshots: unknown flag %s\n", a)
			return "", "", outMode, 1
		default:
			fmt.Fprintf(os.Stderr, "resticle snapshots: unexpected argument %s\n", a)
			return "", "", outMode, 1
		}
	}
	return repo, latest, outMode, -1
}

func cmdBackup(configFlag string, mode output.Mode, args []string) int {
	repo, dryRun, mode, errCode := parseRepoDryRunArgs("backup", backupHelp, mode, args)
	if errCode >= 0 {
		return errCode
	}
	cfg, err := loadConfigRequired(configFlag)
	if err != nil {
		return cmdErr(mode, err.Error())
	}
	return resticx.Backup(cfg, resticx.BackupOptions{
		Repo:    repo,
		DryRun:  dryRun,
		Verbose: dryRun && !mode.IsJSON(),
		Mode:    mode,
	})
}

func cmdInit(configFlag string, mode output.Mode, args []string) int {
	repo, dryRun, mode, errCode := parseRepoDryRunArgs("init", initHelp, mode, args)
	if errCode >= 0 {
		return errCode
	}
	cfg, err := loadConfigRequired(configFlag)
	if err != nil {
		return cmdErr(mode, err.Error())
	}
	return resticx.Init(cfg, resticx.InitOptions{
		Repo:   repo,
		DryRun: dryRun,
		Mode:   mode,
	})
}

// parseRepoDryRunArgs parses --repo / --dry-run / --output for backup and init.
// errCode is -1 when parsing succeeded; otherwise it is the process exit code.
func parseRepoDryRunArgs(cmd string, helpFn func() string, mode output.Mode, args []string) (repo string, dryRun bool, outMode output.Mode, errCode int) {
	outMode = mode
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			fmt.Print(helpFn())
			return "", false, outMode, 0
		case a == "--repo":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: --repo requires a name")
				return "", false, outMode, 1
			}
			i++
			repo = args[i]
		case a == "-n" || a == "--dry-run":
			dryRun = true
		case a == "--json":
			return "", false, outMode, rejectDeprecatedOutput("--json", "json")
		case a == "--plain":
			return "", false, outMode, rejectDeprecatedOutput("--plain", "plain")
		case a == "--output":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "resticle: --output requires plain|json")
				return "", false, outMode, 1
			}
			i++
			outMode = output.Resolve(args[i], "")
		case strings.HasPrefix(a, "--output="):
			outMode = output.Resolve(strings.TrimPrefix(a, "--output="), "")
		case len(a) > 0 && a[0] == '-':
			fmt.Fprintf(os.Stderr, "resticle %s: unknown flag %s\n", cmd, a)
			return "", false, outMode, 1
		default:
			fmt.Fprintf(os.Stderr, "resticle %s: unexpected argument %s\n", cmd, a)
			return "", false, outMode, 1
		}
	}
	return repo, dryRun, outMode, -1
}

func rejectDeprecatedOutput(flag, mode string) int {
	fmt.Fprintf(os.Stderr, "resticle: %s is deprecated; use --output %s instead\n", flag, mode)
	return 1
}

func resolveExcludeFile(configFlag, fileFlag string) (string, error) {
	if fileFlag != "" {
		return filepath.Abs(fileFlag)
	}
	cfg, err := loadConfigOptional(configFlag)
	if err != nil {
		return "", err
	}
	if cfg != nil {
		return cfg.ExcludeFile(), nil
	}
	return excludefile.DefaultPath()
}

// resolveMarkers loads exclude-if-present / exclude-caches from config.yml
// (defaults: .nobackup + CACHEDIR.TAG) so excludes/check match backup.
func resolveMarkers(configFlag string) *pattern.Markers {
	cfg, err := loadConfigOptional(configFlag)
	if err != nil || cfg == nil {
		return pattern.DefaultMarkers()
	}
	return pattern.NewMarkers(cfg.MarkersNames(), cfg.ExcludeCachesEnabled())
}

type checkMetaJSON struct {
	ExcludeFile  string `json:"exclude_file"`
	PatternCount int    `json:"pattern_count"`
	FileExists   bool   `json:"exclude_file_exists"`
}

type checkJSON struct {
	Path    string        `json:"path"`
	Result  string        `json:"result"`
	HitPath string        `json:"hit_path,omitempty"`
	Pattern string        `json:"pattern,omitempty"`
	Meta    checkMetaJSON `json:"meta"`
}

func runCheck(mode output.Mode, excludeFile, target string, markers *pattern.Markers) int {
	abs, err := filepath.Abs(target)
	if err != nil {
		return cmdErr(mode, err.Error())
	}

	out := checkJSON{
		Path:   abs,
		Result: "include",
		Meta: checkMetaJSON{
			ExcludeFile: excludeFile,
			FileExists:  false,
		},
	}

	var patterns []string
	doc, err := excludefile.OpenRead(excludeFile)
	if err != nil {
		if !os.IsNotExist(err) {
			return cmdErr(mode, err.Error())
		}
	} else {
		patterns = doc.Patterns()
		out.Meta = checkMetaJSON{
			ExcludeFile:  doc.Path,
			PatternCount: len(patterns),
			FileExists:   true,
		}
	}

	stack := &pattern.Stack{
		Patterns: pattern.NewMatcher(patterns),
		Markers:  markers,
	}
	r := pattern.Check(stack, abs)
	if r.Excluded {
		out.Result = "exclude"
		out.HitPath = r.HitPath
		out.Pattern = r.Pattern
		return writeCheck(mode, out, 2)
	}
	return writeCheck(mode, out, 0)
}

func writeCheck(mode output.Mode, out checkJSON, code int) int {
	if mode.IsJSON() {
		if err := output.Encode(out); err != nil {
			fmt.Fprintf(os.Stderr, "resticle: %v\n", err)
			return 1
		}
		return code
	}
	fmt.Printf("%s  %s\n", out.Result, out.Path)
	if out.HitPath != "" && out.HitPath != out.Path {
		fmt.Printf("  hit_path: %s\n", out.HitPath)
	}
	if out.Pattern != "" {
		fmt.Printf("  pattern: %s\n", out.Pattern)
	}
	fmt.Fprintf(os.Stderr, "file: %s (%d patterns)\n", out.Meta.ExcludeFile, out.Meta.PatternCount)
	return code
}

func cmdErr(mode output.Mode, msg string) int {
	if mode.IsJSON() {
		_ = output.Encode(map[string]any{
			"result": "error",
			"error":  msg,
		})
	} else {
		fmt.Fprintf(os.Stderr, "resticle: %s\n", msg)
	}
	return 1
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
	cfg, _ := config.DefaultPath()
	fmt.Fprintf(os.Stdout, `resticle — thin restic front-end (excludes TUI + backup wrapper)

Usage:
  resticle [global flags] <command> [args]

Commands:
  excludes [root]     interactive exclude-file editor (ncdu-style)
  exclude PATH        add PATH (or glob) to the exclude file
  check -c PATH       would PATH be included/excluded
  config              print config.yml with passwords masked
  init                restic init for each configured repository
  backup              run restic backup for each repository
  snapshots           list restic snapshots for each repository
  unlock              remove stale restic locks
  help                show this help

Global:
  --config PATH       config.yml (default: $RESTICLE_CONFIG or
                      ~/.config/resticle/config.yml)
  --output MODE       plain (default) | json
  -V, --version
  -h, --help

Environment:
  RESTICLE_CONFIG          config.yml path
  RESTICLE_EXCLUDES_FILE   default excludes path (no config)
  RESTICLE_OUTPUT          json | plain

Default config path:
  %s

See: resticle excludes -h | resticle exclude -h | resticle check -h
     resticle config -h | resticle init -h | resticle backup -h
     resticle snapshots -h | resticle unlock -h
`, cfg)
}

func excludeHelp() string {
	return `resticle exclude — add or remove exclude-file lines

Usage:
  resticle exclude PATH [PATH…]
  resticle exclude --include PATH
  resticle exclude --remove PATH

Paths are stored as escaped absolute patterns. Bare globs (*.log) are kept.
The file is rewritten: comments, then patterns sorted ignoring a leading !.
--include writes a ! carve-out (it cannot reopen an excluded directory).

Flags:
  -f, --file PATH     exclude file (overrides config exclude.file)
  --include           add a ! re-include pattern
  --remove            drop matching lines
  --output plain|json output format
`
}

func configHelp() string {
	return `resticle config — print resolved config with passwords masked

Usage:
  resticle config

Flags:
  --output plain|json output format
`
}

func unlockHelp() string {
	return `resticle unlock — restic unlock for configured repositories

Usage:
  resticle unlock [flags]

Flags:
  --repo NAME         only this repository
  --remove-all        pass restic unlock --remove-all
  --output plain|json NDJSON events or plain logs

Exit: restic status (0 ok, 1 error, 10 missing repo, 11 locked, 12 bad password)
`
}

func snapshotsHelp() string {
	return `resticle snapshots — list snapshots for configured repositories

Usage:
  resticle snapshots [flags]

Flags:
  --repo NAME         only this repository
  --latest N          pass restic snapshots --latest N
  --output plain|json NDJSON events or plain logs

Exit: restic status (0 ok, 1 error, 10 missing repo, 11 locked, 12 bad password)
`
}

func excludesHelp() string {
	return `resticle excludes — TUI over the exclude file

Usage:
  resticle excludes [flags] [root]

Flags:
  -f, --file PATH     exclude file (overrides config exclude.file)
  --output plain|json post-TUI result format
`
}

func checkHelp() string {
	return `resticle check — one-off path included/excluded query

Usage:
  resticle check -c PATH
  resticle check PATH

Flags:
  -c, --check PATH    path to evaluate
  -f, --file PATH     exclude file (overrides config)
  --output plain|json output format (JSON result stays include|exclude)

Exit: 0 included, 2 excluded, 1 error
`
}

func initHelp() string {
	return `resticle init — create restic repositories from config

Usage:
  resticle init [flags]

Loops each repository (or --repo NAME) and runs restic init with
location/password from config (via environment variables, not argv).

Flags:
  --repo NAME         only this repository
  -n, --dry-run       show what would run; do not init
  --output plain|json NDJSON events or plain logs

Exit: restic status (0 ok, 1 error, 10 missing repo, 11 locked, 12 bad password).
If several repos run, a harder failure wins over a softer one.
`
}

func backupHelp() string {
	return `resticle backup — restic backup for configured repositories

Usage:
  resticle backup [flags]

Loops each repository (or --repo NAME) and runs one restic backup with
all sources. Repo location/password are passed via environment variables
(not argv).

Flags:
  --repo NAME         only this repository
  -n, --dry-run       pass --dry-run to restic; print loop plan
  --output plain|json NDJSON events or plain logs

Exit: restic status (0 ok, 3 incomplete, 1 error, 10/11/12 repo errors).
If several repos run, a harder failure wins over 3.
`
}
