#!/bin/sh
# With no arguments, run "resticle backup" on $SCHEDULE.
# With arguments, run them instead: entrypoint.sh resticle init
set -eu

if [ "$#" -gt 0 ]; then
    exec "$@"
fi

if [ ! -f "$RESTICLE_CONFIG" ]; then
    echo "entrypoint: no config at $RESTICLE_CONFIG (mount one at /config)" >&2
    exit 1
fi

crontab=/tmp/crontab
printf '%s resticle backup\n' "$SCHEDULE" > "$crontab"
supercronic -test "$crontab"
# Full path: as PID 1, supercronic re-executes itself by argv[0].
exec /usr/bin/supercronic "$crontab"
