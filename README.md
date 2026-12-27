# resticle

Thin restic front-end: **config.yml** + exclude-file TUI + a few verbs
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
| `check -c PATH` | would path be included/excluded |
| `config` | print resolved config with passwords masked |
| `init` | `restic init` for each configured repository |
| `init --repo NAME` | init one repository only |
| `backup` | loop each repo → one `restic backup` with all sources |
| `backup --repo NAME` | one repository only |
| `backup -n` / `--dry-run` | plan + `restic --dry-run` |
| `snapshots` | `restic snapshots` for each repository |
| `unlock` | `restic unlock` for each repository |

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

### Excludes TUI

```bash
resticle excludes /home/user
resticle excludes -f ./excludes.txt /
```

Tri-state checkboxes; globs stay in the file; absolute paths under the root
sync with the tree. Lock: `.<file>.tmp` (nano-style). The status line explains
the highlighted row (glob, marker, path exclude, or `!` carve-out). On save the
file is rewritten as comments, then patterns sorted alphabetically while
ignoring a leading `!`. A carve-out stays next to the path it re-includes, so
a later, more specific exclude can still drop children of a reopened directory.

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

Exit `0` included, `2` excluded, `1` error.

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

Per repository: one restic invocation with **all** `sources` (one snapshot).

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
make build && make test && make cross
./bin/resticle --version
```

## Roadmap

- Orphan path cleanup in exclude file
- Global pattern editor (`g`)
- `resticle mount` TUI (repos → snapshots)
- restic dry-run oracle / audit verb
- Windows path polish

## Out of scope (for now)

Scheduling (the [container](docker/README.md) handles it), retention/forget UI,
alerting, multi-host fleet.
