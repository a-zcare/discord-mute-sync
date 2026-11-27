# Discord Mute Sync

A private group mute list for Discord Desktop. The Vencord menu prototype opens the shared dashboard for the selected user. Group entries sync over WebSocket. Participants apply Discord audio changes and confirm them manually.

[По-русски](README.ru.md) · [Installation](INSTALLATION.md) · [Architecture](ARCHITECTURE.md) · [Test results](TEST_RESULTS.md) · [Release readiness](RELEASE_READINESS.md)

Run `make test` and `make build` to verify the server locally. Configure `.env` and run `docker compose up -d --build` for an HTTPS deployment. The standalone server is MIT and the Vencord plugin is GPL-3.0-or-later.
