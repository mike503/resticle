# resticle

Thin restic front-end: **config.yml** + include/exclude TUI + a few verbs
(borgmatic-shaped, not a full backup suite).

## Install

```bash
make build
./bin/resticle --help
```

### Releases

- **`main`** = trunk. Every push runs CI; snapshot binaries upload as Actions
  artifacts (14-day retention), not as a GitHub Release.
- **`vX.Y.Z` tags** = the only GitHub Releases. Cut when you want something
  installable: `git tag v0.2.0 && git push origin v0.2.0`.
- Skip long-lived `release/v*` branches until you need to patch an old major
  while trunk has moved on.
- User-facing changes are recorded in [`CHANGELOG.md`](CHANGELOG.md).

Artifact names match other mike503 Go tools:
`resticle-<ver>-<os>-<arch>[.exe]` (e.g. `resticle-0.2.0-linux-amd64`).

Version is injected at link time (`-X main.Version=…`). Locally `make build`
uses `git describe`; override with `make dist-all VERSION=0.2.0`.

### Updating

```bash
resticle self-update -n   # is there a newer release?
resticle self-update      # install it
```

It downloads the release binary for your OS and CPU, checks its sha256 and
replaces the running one, so it needs write access to that folder. It only works
on release builds.

`resticle backup` also does this by itself, after the backup, looking at most
once a day. A failed update only warns. To turn it off or look less often:

```yaml
resticle:
  auto_update: false       # default true
  check_interval: 168h     # default 24h
```

The container image never updates itself: pull a new image and recreate the
container.

## Docker

To run backups on a schedule in a container, see [`docker/`](docker/README.md).

## Config

Default: `~/.config/resticle/config.yml` (or `$RESTICLE_CONFIG`).

See [`config.example.yml`](config.example.yml). Keep it `0600` if it holds passwords.
Usage recipes: [`docs/EXAMPLES.md`](docs/EXAMPLES.md).

```yaml
# Defaults (omit unless overriding):
# exclude:
#   file: excludes.txt
#   caches: true                 # --exclude-caches (CACHEDIR.TAG)
#   present: [.nobackup]         # --exclude-if-present; [] disables
# hostname: <machine>
# output: plain
# restic:
#   auto_update: true            # set false to skip self-update + warnings

repositories:
  primary:
    location: rest:https://backup.example/repo
    password: "…"                # or password_file: …
  local:
    location: /mnt/backup/restic-local
    password_file: local.pass

sources:
  - /etc
  - /home/user

backup:
  extra_args:
    - --one-file-system
```

## Include or exclude mode

`mode:` in config.yml picks what drives the backup.

| | `mode: exclude` (default) | `mode: include` |
|---|---|---|
| Backs up | `sources`, minus the exclude file | what the include file lists, minus the exclude file |
| New files and folders | backed up automatically | skipped unless a line or ticked folder covers them |
| The risk | backing up things you did not want | forgetting to add something |

**Use exclude mode** when you want set-it-and-forget-it: the directories are not
full of logs, caches, churn and other cruft, so you do not have to keep
revisiting exclusion rules.

**Use include mode** when you know what you want and the rest is noise, such as
a container `appdata` tree where each app has a few files worth keeping. Review
it when you add something new: nothing will tell you it is missing.

```yaml
mode: include
include:
  file: includes.txt   # default, next to config.yml
```

`sources` cannot be set in include mode, and `include:` cannot be set without
`mode: include`.

### Include file

restic's `--files-from` format: one absolute path or wildcard per line, plus `#`
comments.

```
# appdata
/mnt/cache/appdata/*/docker.txt
/mnt/cache/appdata/radarr/radarr.db*
/mnt/cache/appdata/mariadb/databases
```

- Wildcards do not cross `/`, and `**` does not recurse.
- No `!` lines and no `$VARIABLE` expansion.
- A literal `* ? [ ] \` in a filename is escaped with a backslash, and a trailing
  space is written `[ ]`. The tree and `resticle include` do this for you.
- A line that matches nothing is reported by restic and skipped; the backup
  still exits 0.

**Excludes do not apply to a listed item itself.** Exclude patterns, `.nobackup`
and cache markers filter what restic finds *inside* a listed folder. A file that
is listed or matched by a wildcard is backed up even if an exclude matches it,
and markers above a listed path are ignored.

Include mode runs restic with `--group-by=host`, because a wildcard matching a
new file changes the path set and restic would otherwise lose the parent
snapshot. If you run `restic forget` yourself, pass `--group-by host` there too.

## Commands

```bash
resticle [--config PATH] [--output plain|json] <command> …
```

| Command | What |
|---------|------|
| `excludes [root]` | ncdu-style TUI over the exclude file |
| `exclude PATH` | add a path or glob to the exclude file |
| `exclude --include PATH` | add a `!` carve-out |
| `exclude --remove PATH` | drop matching exclude-file lines |
| `includes [root]` | tree TUI over the include file |
| `include PATH` | add a path or wildcard to the include file |
| `include --remove PATH` | drop matching include-file lines |
| `check -c PATH` | would path be included/excluded |
| `config` | print resolved config with passwords masked |
| `init` | `restic init` for each configured repository |
| `init --repo NAME` | init one repository only |
| `backup` | loop each repo → one `restic backup` with all sources or includes |
| `backup --repo NAME` | one repository only |
| `backup -n` / `--dry-run` | plan + `restic --dry-run` |
| `backup -v` / `--verbose` | list every file; combine with `-n` to preview |
| `snapshots` | `restic snapshots` for each repository |
| `unlock` | `restic unlock` for each repository |
| `rm PATH` | remove a path from snapshots and free its space |
| `self-update` | replace the binary with the latest release (`-n` only checks) |

**Output mode** (default `plain`): config `output:` → `$RESTICLE_OUTPUT` → `--output` (CLI wins).
In JSON mode, stdout is JSONL only: resticle events plus wrapped restic lines
(`{"event":"restic","repo":"…","level":"info"|"warn",…}` — stdout→info, stderr→warn);
restic is also invoked with `--json` so its status objects appear as `data`.
(`--json` / `--plain` are rejected with a deprecation notice; use `--output`.)

| Env | Purpose | Default |
|-----|---------|---------|
| `RESTICLE_CONFIG` | config.yml path | `~/.config/resticle/config.yml` |
| `RESTICLE_EXCLUDES_FILE` | excludes path when no config | `~/.config/resticle/excludes.txt` |
| `RESTICLE_OUTPUT` | `json` or `plain` | `plain` |

Repo location/password are passed to restic via **environment variables**
(`RESTIC_REPOSITORY`, `RESTIC_PASSWORD` / `RESTIC_PASSWORD_FILE`), never argv.

### Sizes

The **selected** column is the size of the files restic would back up from each
row, and the top line the sum for the folder you are in. It is size on disk:
restic deduplicates and compresses, so the repository grows by less. `t` adds a
**total** column with whole folder sizes, which means reading everything, so it
is off until asked for. Sorting by size (`S`) uses what has been counted so far.

| Key | Does |
|-----|------|
| `↑` `↓` | move |
| PgUp / PgDn | page |
| Home / End | top / bottom of the list |
| `→` or Enter | open a folder |
| `←` or Backspace | up a folder |
| Space | tick or untick |
| `i` / `x` | tick / untick |
| `S` | sort by name or size |
| `t` | show total sizes for every folder listed |
| `r` | recount this folder and those above it, keeping ticks |
| `s` or `w` | save |
| `h` or `?` | key list |
| `q` or Ctrl+C | quit |

### Removing a path from snapshots

```bash
resticle rm -n /mnt/cache/appdata/app/huge.bin   # what would be affected
resticle rm /mnt/cache/appdata/app/huge.bin      # asks first; -f does not
```

This runs `restic rewrite --forget` and then `restic prune` on each repository,
for this host's snapshots (`--all-hosts` for all). It cannot be undone. Your
include and exclude files are not changed, so if the file is still on disk the
next backup adds it again unless you `resticle exclude` it. A folder is removed
with everything in it. Names are taken literally, so a quoted `*` matches only a
`*` in a file name; unquoted, your shell expands it first. In include mode a
path listed by name is backed up despite excludes: remove that line too.

### Saving and quitting

In both tree editors `s` (or `w`) saves and keeps the editor open. `q` and
Ctrl+C leave at once; with unsaved changes they first offer Save and exit (the
default), Exit without saving, and Cancel.

### Excludes TUI

```bash
resticle excludes /home/user
resticle excludes -f ./excludes.txt /
```

Globs stay in the file; literal paths under the root sync with the tree. Lock:
`.<file>.tmp` (nano-style). The status line explains the highlighted row. On
save the file is rewritten as comments, then patterns sorted alphabetically
while ignoring a leading `!`. A carve-out stays next to the path it re-includes,
so a later, more specific exclude can still drop children of a reopened
directory.

### Includes TUI

```bash
resticle includes /mnt/cache/appdata
```

Nothing is selected until you tick it. Space ticks or unticks.

- Unticking something inside a ticked folder adds a line to the **exclude** file,
  so files added to that folder later are still backed up.
- Items matched by a wildcard line cannot be unticked; edit the file.
- Saving changes only literal paths under the root you opened. Wildcards,
  comments and line order are kept, and new paths go at the end.

### Tree symbols

| Symbol | Meaning |
|---|---|
| `[x]` | everything inside is backed up |
| `[ ]` | nothing is |
| `[-]` | partly |
| `[?]` | not determined yet |
| `[#]` | locked: a pattern or marker excludes it |

Folders are scanned in the background, so `[?]` turns into an answer as the scan
reaches them. It stays for folders that cannot be read, and when
`backup.extra_args` holds `--exclude…` flags the tree cannot evaluate.

### Exclude (CLI)

```bash
resticle exclude /home/user/Downloads
resticle exclude '*.log'
resticle exclude --include /home/user/keep.log
resticle exclude --remove /home/user/Downloads
```

Paths become escaped absolute patterns. Bare globs are stored as written.
CLI edits take the same lock as the TUI and refuse to run if it is held.

### Check

```bash
resticle --output json check -c /home/user/.cache/foo
# {"path":"...","result":"exclude",...}   # result values stay include|exclude
resticle --output plain check -c /home/user/.cache/foo
# exclude  /home/user/.cache/foo
```

Exit `0` included, `2` excluded, `1` error. In include mode, `exclude` also
covers paths that no include line selects, and the output says why.

### Init

```bash
resticle init
resticle init --repo local
resticle init --dry-run
```

Uses each repo’s `location` + `password` / `password_file` from config (env
vars for restic, nothing secret on argv).

### Backup

```bash
resticle backup
resticle backup --repo local
resticle backup --dry-run
```

Per repository: one restic invocation with **all** `sources`, or the include
file (one snapshot).

Backup, init, snapshots, and unlock pass through restic’s exit code. Across
repositories, `3` (incomplete backup) is kept unless a harder failure occurs.

### Config / snapshots / unlock

```bash
resticle config
resticle snapshots --repo local --latest 5
resticle unlock
resticle unlock --remove-all
```

`config` never prints passwords (`***`). Repo location and `password_file`
paths are shown.

## Build

```bash
make build && make test && make dist-all
./bin/resticle --version
```

## Tests

`make test` runs the unit tests. `make report` runs the end-to-end scenarios:
the real binary against a real restic repository, with the tree editors driven
in `tmux`. It needs both installed and writes `dist/resticle-test-report.html`,
one page with each scenario's explanation, commands, screens, checks and result.

CI runs the scenarios before publishing anything. Snapshot artifacts and GitHub
Releases include the report for the Linux x86_64 binary they ship.

## Roadmap

- Orphan path cleanup in exclude file
- Global pattern editor (`g`)
- `resticle mount` TUI (repos → snapshots)
- restic dry-run oracle / audit verb
- Windows path polish

## Out of scope (for now)

Scheduling (the [container](docker/README.md) handles it), retention/forget UI,
alerting, multi-host fleet.

## License

MIT. See [LICENSE](LICENSE).
