# Discord Mute Sync

A private group mute list for Discord Desktop. The Go server manages groups, invitations and the browser dashboard. The optional Vencord plugin pairs with the server and syncs group entries over secure WebSocket. Automatic voice mute is experimental and opt-in.

[По-русски](README.ru.md) · [Installation](INSTALLATION.md) · [Architecture](ARCHITECTURE.md) · [Test results](TEST_RESULTS.md) · [Release readiness](RELEASE_READINESS.md)

## Components and licenses

- [`server/`](server/) is the standalone Go server under [MIT](server/LICENSE). It embeds the browser dashboard in `web/` and runs independently of Vencord. The [root MIT license](LICENSE) covers the project's own code outside `plugin/`, including the dashboard and custom installer source.
- [`plugin/`](plugin/) is an optional Vencord user plugin under [GPL-3.0-or-later](plugin/LICENSE). Vencord and the upstream Vencord Installer bundled with Windows Setup retain their own licenses and notices. Corresponding source is linked by pinned commit in the [installer documentation](installer/README.md).

Run `make test` and `make build` to verify the server locally. See [Installation](INSTALLATION.md) for independent server setup, backups and Windows installer rollback.

## Discord client modification risk

Vencord modifies the Discord Desktop client without Discord's authorization. Discord's Terms of Service prohibit unauthorized software designed to modify its services. Use may risk account restrictions, and Discord updates can break the plugin. The browser dashboard and manual mute workflow can be used without Vencord. [Discord Terms of Service](https://discord.com/terms) · [Vencord FAQ](https://vencord.dev/support/#frequently-asked-questions)
