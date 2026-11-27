# Architecture

The Windows Discord Desktop prototype adds a Vencord context-menu item. It opens the configured HTTPS dashboard with the selected Discord ID and the current client account in a URL fragment. The dashboard removes the fragment and keeps the pending selection in the tab. A verified OAuth2 account must match the account hint before the dashboard shows group actions for that selection. The hint is UI context. The server derives the author of every mutation from its own session.

The Go binary serves the dashboard and WebSocket. OAuth2 uses Discord's `identify` scope. The server exchanges the authorization code, requests the profile and creates a revocable device session. The session cookie is HTTP-only and secure. Device and invitation credentials are hashed in SQLite. Group passwords use Argon2id. Group enrollment needs a single-use invitation and the group password.

Each mute source belongs to a group, target, and initiating account. The first add or effective removal writes both the source change and a revisioned event in one transaction. The server signals connected group subscribers after commit. Subscribers fetch only revisions after their cursor. A reconnect in the same tab keeps the cursor and applies deltas. A fresh tab replays history. Socket ping/pong detects dead connections. Browser reconnect uses exponential backoff with jitter.

An active group mute has one or more sources. Personal exceptions are scoped to the current account. Delivery receipts record the highest received revision per browser device. A manual confirmation records the user's statement for a target revision. Discord's audio state remains in Discord.

SQLite uses WAL. The schema is versioned with `PRAGMA user_version`. The application uses one SQLite connection for short operations. The Caddy reverse proxy terminates TLS and forwards WebSocket upgrades. The application serves static HTML, CSS, and JavaScript without a frontend runtime dependency.

See [Vencord compatibility](docs/VENCORD.md) for the local mute mechanism and licensing.


Alpha also supports a direct plugin WebSocket. An authenticated dashboard session issues an eight-hour, group-scoped pairing code. The database stores its hash. The plugin sends the code as the first WSS frame and checks account continuity locally. The server verifies the code, account, linked browser session and current membership. It persists mutations before acknowledgements and broadcasts. Incoming events affect the shared list. Audio diagnostics are separate, opt-in operations on the chosen active connection.

Alpha.2 adds the `mute-sync.alpha2` subprotocol while retaining Alpha.1 compatibility. Reconnect resumes revisions in memory. A fresh renderer replays the group journal and restores pending operations from per-account IndexedDB. A write acknowledgement means SQLite has committed the transaction. Client operation IDs and mutations are committed together. The client sends separate delivery receipts. An expired or revoked credential stops retries.

Audio application is an opt-in experiment. The plugin reconciles against current voice membership and uses only the active default connection. It records which mutations it made for that connection and consults the ordinary mute store before releasing them. Engine state is shown independently of audible behavior.
