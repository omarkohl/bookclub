#!/bin/sh
# Installed as "bookclub", so that `docker compose exec bookclub bookclub ...`
# also runs without root rights.
set -eu
app=/usr/local/lib/bookclub/bookclub

# Started with `user:` or --user: there are no rights to drop.
[ "$(id -u)" = 0 ] || exec "$app" "$@"

PUID=${PUID:-10001}
PGID=${PGID:-10001}
for id in "$PUID" "$PGID"; do
	case $id in
	'' | *[!0-9]*)
		echo "PUID and PGID must be numbers, not \"$id\"" >&2
		exit 1
		;;
	esac
done

# Volumes from versions that ran as root, or a changed PUID or PGID.
find /data \( ! -user "$PUID" -o ! -group "$PGID" \) -exec chown -h "$PUID:$PGID" {} +
exec su-exec "$PUID:$PGID" "$app" "$@"
