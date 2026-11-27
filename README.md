# Discord Mute Sync

Lightweight, secure, real-time synchronization of personal Discord voice mutes across multiple authorized accounts.

[По-русски](README.ru.md) · [Implementation research](FEASIBILITY.md)

The initial repository contains documentation and CI configuration. The Discord integration is pending validation.

## CI

When a root Makefile is added with the application, it must expose `make test` and `make build`. CI runs both targets automatically. Until then it reports those checks as skipped and scans Git history for secrets.

See [security reporting](SECURITY.md), [privacy](PRIVACY.md), and the [MIT license for original project code](LICENSE).
