#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
binary=${1:-dist/mute-sync-server}
test -x "$binary"
getent passwd mute-sync >/dev/null || useradd --system --no-create-home --shell /usr/sbin/nologin mute-sync
install -d -m 0700 /etc/mute-sync
if [ ! -e /etc/mute-sync/config ]; then
    install -m 0600 .env.example /etc/mute-sync/config
fi
if [ -e /usr/local/bin/mute-sync-server ]; then
    echo 'Use deploy/update.sh for an existing installation.' >&2
    exit 1
fi
install -m 0755 "$binary" /usr/local/bin/mute-sync-server
install -m 0644 deploy/mute-sync.service /etc/systemd/system/mute-sync.service
systemctl daemon-reload
