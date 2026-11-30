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

Download `MuteSync-Setup-Windows.exe` and `SHA256SUMS` from the draft/release assets and verify the checksum before running. The x64 installer embeds the pinned Vencord custom plugin build and the official Vencord Installer CLI. It uses native Win32 controls, so Windows PowerShell, .NET WinForms, Node.js, Git, and a separate Vencord installer are not setup prerequisites. It supports standard Discord Desktop Stable on Windows x64.

Close Discord from the system tray, launch the installer, review the Vencord and server consent checkboxes, and select Install, Update, Repair, or Uninstall. It preserves settings and refuses to replace a Vencord build containing unrelated custom user plugins. It backs up supported builds before replacement. After installation it starts Discord and opens the configured dashboard. The server invitation/password and Discord OAuth consent remain user actions.

For support diagnostics, run `MuteSync-Setup-Windows.exe --debug`. The installer always writes `%TEMP%\MuteSync-Installer.log`; inspect it before sharing. For source reproduction and upstream licenses, see `SOURCE.md` in the release and the pinned [Vencord commit `ff5810de5ac3`](https://github.com/Vendicated/Vencord/tree/ff5810de5ac334c912321d7528d6d923d28c2db5). See [Vencord Docs](https://docs.vencord.dev/) for the risks of using an unofficial client modification.

## Connect a friend

Open the dashboard and sign in via Discord OAuth2 using the same account as Discord Desktop. Under **Join a private group**, enter the group ID, the one-time invitation and the group password. Select the group. In Discord, right-click a user and choose **Mute Sync**. The dashboard opens with the selected ID. Save your entry, use Discord's voice controls to apply a personal mute, and confirm manually in the dashboard if appropriate.

For the opt-in observer and runtime test matrix, see [the local mute pilot](docs/LOCAL-MUTE-PILOT.md).
