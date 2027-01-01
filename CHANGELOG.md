# Changelog

All notable changes to resticle are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- MIT license.

### Changed

- In the tree editors `q` and Ctrl+C quit at once when nothing is unsaved.
  Otherwise they offer Save and exit (the default), Exit without saving, and
  Cancel.

## [0.6.0] - 2026-12-28

### Added

- `resticle self-update` installs the latest GitHub release after checking its
  sha256 (`-n` only checks). The container image refuses; pull a new one.
- `resticle backup` installs new releases itself, checking once a day
  (`resticle.auto_update`, default true; `resticle.check_interval`).

## [0.5.0] - 2026-12-28

### Added

- `resticle rm PATH` removes a path from existing snapshots and prunes, after a
  preview and confirmation (`-f` to skip, `-n` to only look).

## [0.4.0] - 2026-12-27

### Added

- The trees show the size of what is selected, per row and for the current
  folder. `t` adds whole folder sizes.
- `r` recounts the current folder and its parents; `h` or `?` shows the keys;
  Home and End jump to the top and bottom.

### Removed

- The vim keys `h` `j` `k` `l` and Ctrl+U / Ctrl+D. Use the arrows and PgUp /
  PgDn; `h` now opens help.

### Fixed

- In include mode, an old exclude line on an unlisted parent no longer blocks
  ticking a folder inside it.

## [0.3.1] - 2026-12-27

### Added

- `resticle backup -v` (`--verbose`) lists every file, for one-off checks such
  as `resticle backup -n -v`.

### Changed

- Saving in the tree editors (`s` or `w`) no longer quits. A save with no
  changes writes nothing.
- `q` asks before leaving, with "Exit without saving?" when there are unsaved
  changes.

### Fixed

- Scanning large trees is faster and uses less CPU, the cursor stays
  responsive inside folders with thousands of entries, and many small folders
  no longer resolve one per tenth of a second.

## [0.3.0] - 2026-12-27

### Added

- Progress line in the tree while folders are being scanned.
- End-to-end scenario tests with an HTML report, attached to CI artifacts and
  releases.
- Include mode (`mode: include`): back up only what `includes.txt` lists, using
  restic `--files-from` and `--group-by=host`.
- `resticle includes [root]` tree TUI and `resticle include PATH` /
  `include --remove`. `check` understands include mode.
- [`docker/`](docker/README.md): container that runs `resticle backup` on a cron
  schedule. CI publishes it to `ghcr.io/mike503/resticle`.

- [`docs/EXAMPLES.md`](docs/EXAMPLES.md) with common setup, backup, exclude,
  check, and scripting recipes.

### Changed

- The tree scans folders in the background and shows `[?]` until it knows
  whether one is fully or partly backed up.
- Excludes TUI: saving keeps literal paths that do not currently exist.

### Fixed

- The tree showed `[x]` for folders partly excluded by globs, `!` lines or
  markers until they were opened.
- Excludes TUI could not undo its own entries for names containing `* ? [`, and
  wrote names containing `$` so that restic did not match them.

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

[Unreleased]: https://github.com/mike503/resticle/compare/v0.6.0...HEAD
[0.6.0]: https://github.com/mike503/resticle/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/mike503/resticle/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/mike503/resticle/compare/v0.3.1...v0.4.0
[0.3.1]: https://github.com/mike503/resticle/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/mike503/resticle/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/mike503/resticle/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/mike503/resticle/releases/tag/v0.1.0
