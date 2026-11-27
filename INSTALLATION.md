# Installation

## Go server and Compose

Register a Discord OAuth2 application and allow the redirect `https://YOUR_HOST/oauth/callback`. Configure DNS for the server, then populate a private `.env` from `.env.example`. Keep the OAuth client secret outside Git.

```sh
cp .env.example .env
chmod 600 .env
# Edit .env before launching.
docker compose up -d --build
docker compose ps
```

Caddy terminates HTTPS. The application and its database are reachable only on the internal Compose network. For private access over Tailscale, use a private HTTPS origin registered with Discord and terminate TLS with the operator's Tailscale HTTPS configuration. Keep its backend bound to loopback or the private network. The public Caddy configuration above expects public DNS and inbound ports 80 and 443 for ACME.

Create the first group by entering a separate password of 12–256 bytes in your shell without echo, then supplying it on stdin. The admin invitation is distinct from the password. Invite each participant individually and share both values through a private channel.

```sh
read -rs GROUP_PASSWORD
printf '%s' "$GROUP_PASSWORD" | docker compose exec -T server mute-sync-server create-group friends
unset GROUP_PASSWORD
docker compose exec server mute-sync-server invite friends admin
docker compose exec server mute-sync-server invite friends member
```

The `read -rs` command above uses Bash. Invitations expire after 24 hours and can be used once.

For standalone Ubuntu/Debian, build with Go 1.26.11 or use the Linux binary of the correct architecture. Run `make build`, then `sudo ./deploy/install.sh`. Edit `/etc/mute-sync/config` and start with `sudo systemctl enable --now mute-sync`. Configure a TLS reverse proxy to `127.0.0.1:8080`. Use `systemctl status mute-sync` and `curl http://127.0.0.1:8080/healthz` to check health. The service writes to journald, whose retention is managed by the host. The same `create-group` and `invite` commands work with the standalone binary. Run them as the service account using `MUTE_DB=/var/lib/mute-sync/mute.sqlite`.

The standalone backup, restore and update helpers are under `deploy/`. The backup is a consistent SQLite snapshot containing private group data. Store it in a restricted directory. For Compose, run `docker compose exec server mute-sync-server backup /data/backup.sqlite`, copy it to protected storage, and remove that temporary copy after verifying the export. Restore only with the server stopped and preserve the previous data and SQLite sidecars.

## Windows and Vencord

Use Discord Desktop and Vencord's documented custom source build. Keep an independent checkout of any existing Vencord sources and back up your current build and settings before changing them. Use Node 24 and the pinned pnpm version from upstream's `package.json`.

```powershell
git clone https://github.com/Vendicated/Vencord.git
Set-Location Vencord
git checkout --detach ff5810de5ac334c912321d7528d6d923d28c2db5
New-Item -ItemType Directory -Force src/userplugins | Out-Null
Copy-Item -Recurse <project-path>/plugin/muteSync.discordDesktop src/userplugins/
corepack pnpm install --frozen-lockfile
corepack pnpm build --dev
corepack pnpm test:ts
```

For an existing custom checkout, copy only the Mute Sync directory and preserve the other user plugins. Verify this commit and build before following Vencord's official instructions to install the custom build into Discord. Restart Discord, enable MuteSync in Vencord, and set the dashboard HTTPS URL. To update, replace only this plugin directory and rebuild. To remove Mute Sync, disable it and rebuild from the same source tree with that directory removed. See [Vencord Docs](https://docs.vencord.dev/).

## Connect a friend

Open the dashboard and sign in via Discord OAuth2 using the same account as Discord Desktop. Under **Join a private group**, enter the group ID, the one-time invitation and the group password. Select the group. In Discord, right-click a user and choose **Mute Sync**. The dashboard opens with the selected ID. Save your entry, use Discord's voice controls to apply a personal mute, and confirm manually in the dashboard if appropriate.

For the opt-in observer and runtime test matrix, see [the local mute pilot](docs/LOCAL-MUTE-PILOT.md).
