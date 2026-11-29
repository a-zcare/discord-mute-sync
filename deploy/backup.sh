#!/bin/sh
set -eu
database=${1:?Pass source SQLite file}
backup=${2:?Pass destination SQLite file}
umask 077
MUTE_DB="$database" /usr/local/bin/mute-sync-server backup "$backup"
