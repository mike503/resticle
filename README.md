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
  installable: `git tag v0.1.0 && git push origin v0.1.0`.
- Skip long-lived `release/v*` branches until you need to patch an old major
  while trunk has moved on.

Artifact names match other mike503 Go tools:
`resticle-<ver>-<os>-<arch>[.exe]` (e.g. `resticle-0.1.0-linux-amd64`).

Version is injected at link time (`-X main.Version=…`). Locally `make build`
uses `git describe`; override with `make dist-all VERSION=0.1.0`.

## Config

Default: `~/.config/resticle/config.yml` (or `$RESTICLE_CONFIG`).

See [`config.example.yml`](config.example.yml). Keep it `0600` if it holds passwords.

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
| `check -c PATH` | would path be included/excluded |
| `init` | `restic init` for each configured repository |
| `init --repo NAME` | init one repository only |
| `backup` | loop each repo → one `restic backup` with all sources |
| `backup --repo NAME` | one repository only |
| `backup -n` / `--dry-run` | plan + `restic --dry-run` |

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
sync with the tree. Lock: `.<file>.tmp` (nano-style).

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

Scheduling, retention/forget UI, alerting, multi-host fleet.
