# backup-scope / resticle — full requirements

Captured from the original design brief. Phase 1 auditor and restic-oracle
scanning are **not** implemented yet; the playable TUI denylist writer is.

## Purpose

Answer, by hand and periodically: what is being backed up, what is being
skipped and why, where `.nobackup` markers are, and whether anything new
appeared unclassified. Later: edit scope with tri-state checkboxes and
generate restic exclude patterns.

## Principles

- **restic is the oracle.** Do not write or port a glob matcher. Inclusion
  answers come from `restic backup --dry-run -vv --json`.
- **Never change backups.** Scanning always uses `--dry-run` (hard-coded +
  tested). No real `backup` / `forget` / `prune` / `unlock` / `init` against
  the user repo. Exception: temp-repo mode (own throwaway repo).
- **Fail toward backing up.** New/unknown → included by default.
- **Intent in plain files.** No database.
- **Secrets out of argv and logs.** Env / `env_file` only.

## Build constraints

Go, static binary, `CGO_ENABLED=0`. Linux amd64/arm64 required. Windows amd64
and macOS arm64 must compile. TUI: bubbletea (chosen). restic on PATH or
`restic_path`.

## Config: scope.yml (future)

`restic_path`, `env_file`, `roots` (denylist|allowlist), `base_exclude_files`,
`manual_exclude_file`, `markers`, `caches`, `known_top_level`,
`extra_restic_args`, `state_dir`, `keep_runs`.

## Phase status

| Phase | Status |
|-------|--------|
| Playable tri-state TUI + denylist file | **in progress / first deliverable** |
| Phase 1 read-only viewer/auditor | planned |
| Phase 2 marking, re-include, allowlist, suggestions, apply loop | partial (TUI + denylist only) |
| Phase 3 Windows polish | planned |

See repo README for verify-list and current CLI.
