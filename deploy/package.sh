#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p dist
for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "dist/mute-sync-server-linux-$arch" ./server
done
cp server/LICENSE dist/LICENSE
git archive --format=zip -o dist/mute-sync-plugin.zip HEAD LICENSE plugin installer INSTALLATION.md docs/VENCORD.md
(cd dist && sha256sum mute-sync-server-linux-amd64 mute-sync-server-linux-arm64 LICENSE mute-sync-plugin.zip > SHA256SUMS)
