# resticle in Docker

Runs `resticle backup` on a cron schedule, using
[supercronic](https://github.com/aptible/supercronic). A run that is still going
when the next one is due is not started a second time.

## Build

From the repo root:

```bash
docker build -f docker/Dockerfile -t resticle .
```

Add `--build-arg VERSION=x.y.z` to set what `resticle --version` reports.

## Published image

CI pushes a multi-arch (amd64, arm64) image to `ghcr.io/mike503/resticle`:
`main` as `latest` and the short commit, and each `v*` tag as its version. To use
it instead of building, set `image: ghcr.io/mike503/resticle:latest` in the
compose file.

## Configure

Create `config/config.yml` (mode `0600`):

```yaml
hostname: myhost          # otherwise the container ID, which changes
restic:
  auto_update: false      # rebuild the image to update restic

repositories:
  primary:
    location: rest:https://backup.example/repo
    password: "change-me"

sources:
  - /srv/data
```

To list what to back up instead of using `sources`, set `mode: include` and
edit `config/includes.txt` (see the [main README](../README.md#include-or-exclude-mode)).

Mount sources read-only at the same path they have on the host, so snapshot
paths and excludes match it. For filesystems mounted underneath a source, note
that `--one-file-system` skips them.

A local repository needs its own writable volume, and should not sit inside a
source unless you exclude it.

## Run

With [`compose.example.yml`](compose.example.yml) copied next to `config/`:

```bash
docker compose run --rm resticle resticle init     # once per new repository
docker compose run --rm resticle resticle backup   # test run
docker compose up -d                               # start the schedule
docker compose logs -f
```

| Env | Purpose | Default |
|-----|---------|---------|
| `SCHEDULE` | cron expression for backups | `17 3 * * *` |
| `TZ` | time zone for the schedule | UTC |

In the running container:

```bash
docker exec -it resticle resticle excludes /srv/data
docker exec -it resticle resticle includes /srv/data   # mode: include
docker exec resticle resticle snapshots
docker exec resticle resticle unlock     # after a backup was killed mid-run
```

`/config` must be writable for the excludes and includes commands.

Retention (`restic forget` / `prune`) is not handled.
