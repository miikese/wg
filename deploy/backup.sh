#!/bin/sh
# Connection credentials come from PG* environment/.pgpass, never command arguments.
set -eu
umask 077
: "${PGDATABASE:?set PGDATABASE}"
: "${PGUSER:?set PGUSER}"
: "${PGHOST:?set PGHOST}"
backup_dir=${1:?usage: backup.sh /absolute/backup/directory}
case "$backup_dir" in /*) ;; *) echo 'backup directory must be absolute' >&2; exit 1 ;; esac
mkdir -p "$backup_dir"
temporary=$(mktemp "$backup_dir/.mission-XXXXXX")
trap 'rm -f "$temporary"' EXIT HUP INT TERM
pg_dump --format=custom --no-owner --file="$temporary"
pg_restore --list "$temporary" >/dev/null
backup_path="$backup_dir/mission-$(date -u +%Y%m%dT%H%M%SZ)-$(basename "$temporary").dump"
mv "$temporary" "$backup_path"
trap - EXIT HUP INT TERM
printf '%s\n' "$backup_path"
