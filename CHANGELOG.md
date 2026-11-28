# Changelog

## v0.1.0-alpha.3

- Added admin-only dashboard invitation generation for the selected group. Invitations always grant the member role, expire after 24 hours and can be used once.
- The existing audit log records issuance. The group password is entered separately and used only in the browser to compose the clipboard message.
- The SQLite schema and Alpha.2 Windows client protocol are unchanged.
- Added a graphical Windows installer with the official Vencord CLI bundled, settings backup, restore, and opt-in defaults for the hosted friends group.

## v0.1.0-alpha.2

- Added an opt-in voice engine adapter for active participants, including deferred application, per-connection mute ownership and preservation of independent personal mutes.
- Added automatic WSS reconnect, jittered exponential backoff, heartbeat, a local durable operation queue, delivery receipts, revision replay and transactional operation deduplication.
- Windows pairing uses Electron safeStorage. The server continues to accept the Alpha.1 WSS protocol.
- Added group count, connection errors, message-author and menu indicators, initiator tooltips and advanced diagnostics. Role colors still use RoleColorEverywhere.
- Windows setup now embeds Alpha.2 and preserves the original Vencord build plus the previous Alpha on upgrade. Added a local HTTPS launcher using Caddy.
- The Discord audio engine and live OAuth2 still require a two-computer check with consenting real accounts.
