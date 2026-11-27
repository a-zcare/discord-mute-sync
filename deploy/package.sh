#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p dist
for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "dist/mute-sync-server-linux-$arch" ./server
done
git archive --format=zip -o dist/mute-sync-plugin.zip HEAD plugin installer INSTALLATION.md docs/VENCORD.md
(cd dist && sha256sum mute-sync-server-linux-amd64 mute-sync-server-linux-arm64 mute-sync-plugin.zip > SHA256SUMS)
