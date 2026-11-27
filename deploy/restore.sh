#!/bin/sh
set -eu
backup=${1:?Pass backup SQLite file}
database=/var/lib/mute-sync/mute.sqlite
test -f "$backup"
test "$(sqlite3 -readonly "$backup" 'PRAGMA integrity_check')" = ok
systemctl stop mute-sync
preserved=$(mktemp -d /var/lib/mute-sync/pre-restore.XXXXXX)
for file in "$database" "$database-wal" "$database-shm"; do
    if [ -e "$file" ]; then mv "$file" "$preserved/"; fi
done
install -o mute-sync -g mute-sync -m 0600 "$backup" "$database"
systemctl start mute-sync
printf 'Previous files saved in %s\n' "$preserved"
