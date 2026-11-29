#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
root=$PWD
if [ -n "$(git status --porcelain)" ]; then
    echo "Commit the source before packaging an Alpha." >&2
    exit 1
fi
revision=ff5810de5ac334c912321d7528d6d923d28c2db5
out="$root/dist/v0.1.0-alpha.6"
mkdir -p "$out"
temp=$(mktemp -d)
payload="$root/installer/setup/payload.zip"
if [ -e "$payload" ]; then
    echo "Remove the old installer payload before packaging." >&2
    exit 1
fi
trap 'rm -rf "$temp"; rm -f "$payload"' EXIT

vencord="$temp/vencord"
git init -q "$vencord"
git -C "$vencord" remote add origin https://github.com/Vendicated/Vencord.git
git -C "$vencord" fetch -q --depth=1 origin "$revision"
git -C "$vencord" checkout -q --detach FETCH_HEAD
test "$(git -C "$vencord" rev-parse HEAD)" = "$revision"
mkdir -p "$vencord/src/userplugins"
cp -r plugin/muteSync.discordDesktop "$vencord/src/userplugins/"
(
    cd "$vencord"
    corepack pnpm install --frozen-lockfile
    # Keep runtime platform checks intact when cross-building Windows Setup.
    corepack pnpm build --dev --standalone --disable-updater
    corepack pnpm test:ts
    cd dist
    grep -q 'mute-sync.alpha2' renderer.js
    grep -q 'sealPairing' patcher.js
    grep -q 'secure-storage-backend-unprotected' patcher.js
    zip -q "$payload" patcher.js* preload.js* renderer.js* renderer.css*
)

installer_revision=1852e8afc1dbfae3eea725581441719c92e3a7ec
gh release download v1.5.2 --repo Vencord/Installer --pattern VencordInstallerCli.exe --dir "$temp"
(
    cd "$temp"
    printf '%s  %s\n' cec1ec06df7a90604c8d89fc32cdd6b4aa5fc9e81890bfea14fbc2d03e071556 VencordInstallerCli.exe | sha256sum -c -
    zip -q "$payload" VencordInstallerCli.exe
)
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-H windowsgui" -o "$out/MuteSync-Setup-Windows.exe" ./installer/setup
if [ -n "${MUTESYNC_WINDOWS_TEST_OUTPUT:-}" ]; then
    CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go test -c ./installer/setup -o "$MUTESYNC_WINDOWS_TEST_OUTPUT"
fi
mkdir -p "$temp/windows" "$temp/linux" "$temp/docker" "$temp/source"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -o "$temp/windows/mute-sync-server.exe" ./server
for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$temp/linux/mute-sync-server-linux-$arch" ./server
done
cp README-RU.md .env.example deploy/windows/* "$temp/windows/"
cp README-RU.md .env.example "$temp/linux/"
cp server/LICENSE "$temp/windows/LICENSE"
cp server/LICENSE "$temp/linux/LICENSE"
cp -r deploy "$temp/linux/"
(cd "$temp/windows" && zip -q "$out/MuteSync-Server-Windows.zip" .env.example LICENSE README-RU.md Start-Local.ps1 Caddyfile.local mute-sync-server.exe)
tar -C "$temp/linux" -czf "$out/MuteSync-Server-Linux.tar.gz" .
git archive HEAD Dockerfile .dockerignore compose.yaml Caddyfile .env.example LICENSE README-RU.md go.mod go.sum server web | tar -C "$temp/docker" -xf -
tar -C "$temp/docker" -czf "$out/MuteSync-Docker-Deployment.tar.gz" .
git -C "$vencord" archive HEAD | tar -C "$temp/source" -xf -
mkdir -p "$temp/source/src/userplugins"
cp -r plugin/muteSync.discordDesktop "$temp/source/src/userplugins/"
cp plugin/LICENSE "$temp/source/src/userplugins/muteSync.discordDesktop/LICENSE"
upstream="$temp/upstream-installer"
git init -q "$upstream"
git -C "$upstream" fetch -q --depth=1 https://github.com/Vencord/Installer.git "$installer_revision"
mkdir "$temp/source/official-installer" "$temp/source/mutesync-setup"
git -C "$upstream" archive FETCH_HEAD | tar -C "$temp/source/official-installer" -xf -
git archive HEAD installer/setup deploy/package-alpha.sh LICENSE | tar -C "$temp/source/mutesync-setup" -xf -
tar -C "$temp/source" -czf "$out/MuteSync-Vencord-Source.tar.gz" .
cp "$temp/linux/mute-sync-server-linux-amd64" "$out/"
cp README-RU.md TEST_RESULTS.md CHANGELOG.md docs/UPDATE-ALPHA3-RU.md "$out/"
(
    cd "$out"
    sha256sum MuteSync-Setup-Windows.exe MuteSync-Server-Windows.zip MuteSync-Server-Linux.tar.gz \
        MuteSync-Docker-Deployment.tar.gz MuteSync-Vencord-Source.tar.gz mute-sync-server-linux-amd64 README-RU.md TEST_RESULTS.md CHANGELOG.md UPDATE-ALPHA3-RU.md > SHA256SUMS
    sha256sum -c SHA256SUMS
)
