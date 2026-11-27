#!/bin/sh
set -eu
binary=${1:?Pass verified replacement binary}
backup=${2:?Pass new backup file}
binary=$(realpath "$binary")
backup=$(realpath -m "$backup")
test -x "$binary"
test -x /usr/local/bin/mute-sync-server
cd "$(dirname "$0")"
./backup.sh /var/lib/mute-sync/mute.sqlite "$backup"
staged=$(mktemp /usr/local/bin/.mute-sync-server.XXXXXX)
trap 'rm -f "$staged"' EXIT
install -m 0755 "$binary" "$staged"
cp -p /usr/local/bin/mute-sync-server /usr/local/bin/mute-sync-server.previous
mv "$staged" /usr/local/bin/mute-sync-server
systemctl restart mute-sync
