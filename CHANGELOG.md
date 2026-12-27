# Changelog

All notable changes to resticle are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- [`docker/`](docker/README.md): container that runs `resticle backup` on a cron
  schedule. CI publishes it to `ghcr.io/mike503/resticle`.

- [`docs/EXAMPLES.md`](docs/EXAMPLES.md) with common setup, backup, exclude,
  check, and scripting recipes.

## [0.2.0] - 2026-12-19

### Added

- `resticle unlock` and `resticle snapshots` for each configured repository
  (`--repo`, `--remove-all`, `--latest`).
- `resticle config` prints the resolved config with passwords masked.
- `resticle exclude PATH` adds a path or glob; `--include` writes a `!`
  carve-out; `--remove` drops matching lines. Uses the same lock as the TUI.
- TUI status line explains why the highlighted row is included or excluded
  (glob, marker, path, parent, or `!` carve-out).

### Changed

- Backup, init, snapshots, and unlock now return restic’s exit code.
  Across repositories, a harder failure wins over `3` (incomplete backup).
- Exclude-file saves rewrite comments first, then patterns sorted
  alphabetically while ignoring a leading `!`, so carve-outs stay next to
  the path they re-include.

## [0.1.0] - 2026-12-17

### Added

- First tagged release: `config.yml`, exclude-file TUI, `check`, `init`,
  and `backup`.
- Nested `exclude.file` / `exclude.caches` / `exclude.present` settings
  (`--exclude-caches`, `--exclude-if-present`).
- `--output plain|json` (JSONL events; restic `--json` lines wrapped).
- TUI: tri-state checkboxes, file lock, merge-save, PageUp/PageDown,
  ncdu-style scroll, symlinks shown as leaves.
- GitHub Releases for `v*` tags: linux amd64/arm64 and windows amd64.

### Changed

- `--json` and `--plain` are rejected; use `--output`.

[Unreleased]: https://github.com/mike503/resticle/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/mike503/resticle/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/mike503/resticle/releases/tag/v0.1.0
