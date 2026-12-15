# resticle

Interactive terminal UI over a single restic **exclude file**: walk a tree with
Arq-style tri-state checkboxes, apply global patterns, merge-save absolute
paths back into the same `.txt`.

## Quick start

```bash
make build
./bin/resticle /home/mike
# custom file:
./bin/resticle -f ~/backup/excludes.txt /
# one-off: would this path be backed up?
./bin/resticle -c /home/mike/.config/kopia-warm/config
```

Default file: `~/.config/resticle/excludes.txt` (created `0600` on first run),
or `$RESTICLE_FILE`.

```bash
restic backup --exclude-file=~/.config/resticle/excludes.txt /home/mike
```

### How the file works

| Line kind | In the TUI | On save |
|-----------|------------|---------|
| Globs / names (`nobackup`, `*.log`, `foo/**/bar`, `!…`) | `[#]` locked | Left untouched |
| Absolute paths under the explored root | Checkboxes | Rewritten to match selection |
| Absolute paths outside the root, comments, blanks | Honored if hit; else ignored | Left untouched |

No separate “owned” section — we only rewrite what the tree can round-trip.

## Keys

| Key | Action |
|-----|--------|
| `↑` `↓` / `j` `k` | Move |
| `→` / Enter / `l` | Open directory |
| `←` / `h` / Backspace | Parent |
| Space | Toggle include ↔ exclude |
| `i` / `x` | Force include / exclude |
| `S` | Sort by name or size |
| `w` | Merge-save and quit |
| `q` | Quit without saving |

Lock: sibling `.<filename>.tmp` (nano-style). If present, resticle offers to
break it or open read-only. Unwritable files also open read-only.

### `--check` / `-c`

Evaluates one path against the exclude file (same matcher as the TUI), walking
ancestors so an excluded parent counts. Prints one JSON object on stdout.

```bash
./bin/resticle -c /home/mike/.cache/foo
# {"path":"...","result":"exclude","hit_path":"...","pattern":"...","meta":{"exclude_file":"...","pattern_count":N,"exclude_file_exists":true}}
```

`result` is `"include"` or `"exclude"`. File metadata lives under `meta`. Exit `0` include, `2` exclude, `1` error.

## Build

```bash
make build && make test && make cross
./bin/resticle --version
```

## Roadmap

**Done / now**

- ncdu-like tri-state tree, single exclude file, merge-save, file lock, read-only mode
- Glob patterns applied as `[#]`; path lines sync with checkboxes

**Next**

- **Orphan finder** — scan absolute paths in the exclude file (not globs, unless
  they are hard `/paths`); report missing paths; optional cleanup
- **Global pattern editor** — key like `g` (or a pane/tab) to add/edit/remove
  glob lines in-app; UX TBD (list + preview beats a raw text box)
- restic dry-run as inclusion oracle, markers (`.nobackup`), apply-loop verify
- Windows path polish

### Include-only vs exclude-only?

For normal “backup this tree” workflows, **exclude-only is enough**: pick a root
(or a few roots on the `restic backup` command line / `--files-from`) and manage
what to skip in one exclude file. That matches how restic is usually run.

restic has **no** `--include-file` filter analogous to `--exclude-file`. Closest
allowlist tools are `--files-from` (list sources) plus excludes for holes inside
those sources. A pure include-only TUI is rarely needed for home/server backups;
if we add it later, it would mean emitting `--files-from` + nested excludes, not
inverting the exclude file.

### Verify list (deferred)

1. Marker folder with thousands of direct children: one `excluded_item` each?
2. Dry-run: file contents read? repo lock? empty vs real repo?
3. `--files-from` + directories + excludes interaction
4. Multiple `--exclude-file` ordering with `!`
5. Comments / blank lines in exclude files
6. Escaping on Linux and Windows
7. JSON differences across restic versions

Observed: **restic 0.20.0** (linux/amd64).

## Out of scope (for now)

Real backups, scheduling, forget/prune, alerting, web UI, non-restic backends.
