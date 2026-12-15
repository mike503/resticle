# resticle

Interactive terminal UI for building a restic `--exclude-file` by walking a
directory tree with Arq-style **tri-state** checkboxes (include / exclude /
partial).

Working name — rename freely. This is the first playable slice of a larger
backup-scope tool (read-only auditor + restic-as-oracle come later).

## Quick start

```bash
make build
./bin/resticle /home/mike
# honor global patterns (same as restic --exclude-file):
./bin/resticle -e excludes.txt /home/mike
# write only the manual (checkbox) excludes; base file is never modified:
./bin/resticle -e excludes.txt -o ./manual.exclude /home/mike
```

Then feed **both** files to restic (base first, manual last so `!` lines can cancel):

```bash
restic backup --exclude-file=excludes.txt --exclude-file=./manual.exclude /home/mike
```

A line like `nobackup` in `excludes.txt` marks every path component named `nobackup` as `[#]` in the tree (locked; edit the base file to change). Manual `-o` output omits those paths.

## Keys

| Key | Action |
|-----|--------|
| `↑` `↓` / `j` `k` | Move |
| `→` / Enter / `l` | Open directory |
| `←` / `h` / Backspace | Parent |
| Space | Toggle include ↔ exclude |
| `i` / `x` | Force include / exclude |
| `S` | Sort by name or size |
| `w` | Write exclude file and quit |
| `q` | Quit without writing |

Everything starts **included** (fail toward backing up). Uncheck folders or
files to exclude them. A parent with mixed children shows as partial `[-]`.
Nodes matching `--exclude-file` / `--exclude` show as `[#]` with the pattern
hint and cannot be toggled on in the TUI.

## Pattern rules (denylist)

Generated patterns are anchored absolute paths, sorted and de-duplicated:

- A fully unchecked directory → one exclude for that path (children omitted).
- A partial directory → exclude each unchecked child; recurse into partials.
- Never excludes a directory that still has a selected descendant.
- Glob metacharacters in paths (`* ? [ ] \`) are escaped.

## Build

Static binary, `CGO_ENABLED=0`:

```bash
make build          # bin/resticle
make test
make cross          # linux amd64/arm64, windows amd64, darwin arm64
```

```bash
./bin/resticle --version
# resticle … (verified against restic 0.20.0)
```

## Status / roadmap

**Now (playable):** ncdu-like TUI, tri-state selection, denylist `--exclude-file`
generation, lazy directory load (symlinks skipped, permission errors tolerated).

**Next:** restic dry-run as the inclusion oracle, scan reports, run history,
marker detection (`.nobackup`), apply-loop that re-checks generated patterns
against real restic, allowlist/`--files-from` mode, Windows path polish.

### Verify list (deferred — record results here when run)

1. Marker folder with thousands of direct children: one `excluded_item` each?
2. Dry-run: file contents read? repo lock? empty vs real repo?
3. `--files-from` + directories + excludes interaction
4. Multiple `--exclude-file` ordering with `!`
5. Comments / blank lines in exclude files
6. Escaping `* ? [ \ ` and spaces on Linux and Windows
7. JSON differences across restic versions; minimum supported version

Observed locally while scaffolding: **restic 0.20.0** (linux/amd64).

## Out of scope (for now)

Real backups, scheduling, forget/prune, alerting, web UI, non-restic backends.
