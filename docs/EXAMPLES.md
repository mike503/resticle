# resticle examples

Common workflows. Commands assume the default config at
`~/.config/resticle/config.yml`. Override with `--config PATH` or
`$RESTICLE_CONFIG`.

See also [`README.md`](../README.md) and [`config.example.yml`](../config.example.yml).

## First-time setup

```bash
mkdir -p ~/.config/resticle
cp config.example.yml ~/.config/resticle/config.yml
chmod 600 ~/.config/resticle/config.yml
# edit repositories, passwords, and sources
```

Confirm what resticle resolved. Passwords print as `***`:

```bash
resticle config
resticle --output json config
```

Create the repositories, then take a first snapshot:

```bash
resticle init --dry-run
resticle init
resticle backup --dry-run
resticle backup
```

## Daily backup

```bash
resticle backup
resticle backup --repo local
resticle snapshots --latest 5
```

One `restic backup` runs per repository, with every configured source in
that snapshot. Repo location and password go to restic through the
environment, not argv.

## Would this path be backed up?

```bash
resticle check /home/user/.cache/foo
# exclude  /home/user/.cache/foo
#   hit_path: /home/user/.cache
#   pattern: /home/user/.cache

resticle check -c /home/user/Documents
echo $?    # 0 included, 2 excluded, 1 error
```

JSON keeps `result` as `include` or `exclude`:

```bash
resticle --output json check /home/user/.cache/foo
```

## Browse and edit excludes in the TUI

```bash
resticle excludes /home/user
resticle excludes -f ./excludes.txt /
```

Useful keys: `space` toggle, `i` include, `x` exclude, `→`/`enter` open,
`←` up, PgUp/PgDn, Home/End, `S` sort, `t` total sizes, `r` recount, `h` help, `s` (or
`w`) save, `q` quit. Saving keeps the editor
open; `q` asks before leaving, and warns if there are unsaved changes. The status line says why
the highlighted row is in or out (glob, `.nobackup`, path, parent, or `!`).

If the exclude file is locked, the TUI offers read-only browsing or a
lock break. `resticle exclude` refuses to edit while the lock is held.

## Add or drop excludes from the shell

```bash
resticle exclude /home/user/Downloads
resticle exclude /home/user/Downloads /home/user/Videos
resticle exclude '*.log'
resticle exclude --remove /home/user/Downloads
```

Paths are stored as escaped absolute patterns. A bare glob such as `*.log`
is kept as written. After each edit the file is rewritten: comments first,
then patterns sorted alphabetically while ignoring a leading `!`.

## Carve out one path under a glob

A `!` line re-includes a match. It cannot reopen a directory that was
excluded as a whole; exclude the children (`/dir/*`) and then `!` the
keeper.

```bash
resticle exclude '/home/user/.config/*'
resticle exclude --include /home/user/.config/kopia-warm
resticle check /home/user/.config/kopia-warm
resticle check /home/user/.config/other
```

Or edit the exclude file directly:

```text
/home/user/.config/*
!/home/user/.config/kopia-warm
/home/user/.config/kopia-warm/*
!/home/user/.config/kopia-warm/config
```

## Markers and caches

With defaults, resticle passes `--exclude-caches` and
`--exclude-if-present .nobackup`. Drop a marker to skip a tree without
editing the exclude file:

```bash
touch /home/user/scratch/.nobackup
resticle check /home/user/scratch/tmp.dat
```

Turn markers off in config when you want those trees included:

```yaml
exclude:
  caches: false
  present: []
```

## Alternate config or exclude file

```bash
resticle --config ./config.yml backup --dry-run
RESTICLE_CONFIG=./config.yml resticle snapshots --repo local

resticle excludes -f ./excludes.txt /home/user
resticle exclude -f ./excludes.txt /home/user/Downloads
resticle check -f ./excludes.txt /home/user/Downloads
```

Without a config file, `RESTICLE_EXCLUDES_FILE` selects the exclude path
for `excludes`, `exclude`, and `check`. Backup still needs `config.yml`.

## Scripting with JSON

```bash
resticle --output json backup --repo local
resticle --output json snapshots --latest 1
```

Stdout is JSONL: resticle events (`repo_start`, `restic`, `repo_done`,
`summary`) plus wrapped restic lines. `--json` and `--plain` are rejected;
use `--output`.

A tiny include/exclude probe:

```bash
if resticle check /home/user/src; then
  echo included
else
  case $? in
    2) echo excluded ;;
    *) echo check failed ;;
  esac
fi
```

## After a crash or stale lock

Exclude-file lock (TUI or `exclude` interrupted):

```bash
# TUI: answer y to break a stale lock, or browse read-only
resticle excludes /home/user
```

Restic repository lock left by a killed backup:

```bash
resticle unlock
resticle unlock --repo local
resticle unlock --remove-all    # also drops non-stale locks
```

## Narrow sources, then exclude junk inside them

`sources` is the include list. New files under those trees are backed up.
New sibling directories are not, until you add them.

```yaml
sources:
  - /etc
  - /home/user/Documents
  - /home/user/src
  - /home/user/.config
```

```bash
resticle exclude /home/user/src/old-experiment
resticle exclude 'node_modules'
resticle backup --dry-run
```

## Cron-style wrapper

Scheduling stays outside resticle. A simple host cron can call backup and
keep the exit code (`0` ok, `3` incomplete, `10`/`11`/`12` repo errors):

```bash
#!/bin/sh
set -eu
/usr/local/bin/resticle backup
```

## Back up only a few files from each app (include mode)

In `config.yml`, set `mode: include` and remove `sources`. Then pick what to
keep:

```bash
resticle includes /mnt/cache/appdata                 # tick files and folders
resticle include /boot                               # or add from the CLI
resticle include '/mnt/cache/appdata/*/docker.txt'   # quote wildcards
resticle check -c /mnt/cache/appdata/plex/docker.txt
resticle backup --dry-run
```

If you were passing `--files-from` through `backup.extra_args`, move those lines
into `includes.txt`, add your old `sources` to it, and remove both settings.
