# Changelog

## v0.1.0-alpha.6 (candidate)

- Replaced the generic pairing-save failure with safe stage diagnostics for native IPC encryption, account binding and IndexedDB read/write. Raw exception text, pairing codes and account IDs are never logged or copied.
- Added advanced Run diagnostics and Copy diagnostics controls covering the Vencord native IPC registry, Windows safeStorage backend and round-trip, IndexedDB write/read/delete, server connect-src permission, saved-pairing restoration state and WebSocket status.
- SafeStorage remains required; the `basic_text` backend is rejected instead of weakening credential protection.
- Fixed setup over an existing empty `Vencord/dist`; it is treated as no installed build, and the setup correctly marks the Vencord loader as installer-owned for later removal. Non-empty unknown builds remain protected.
- Compatibility: Alpha.6 keeps the Alpha.2 WSS subprotocol and works with the Alpha.3 Go server API.

- Fixed confirmation handling: Alpha.4 read checkbox HWNDs after destroying their parent window, so `BM_GETCHECK` returned the unchecked state.
- Install, Update and Repair stay disabled until both confirmation checkboxes are checked. `WM_COMMAND` validates the source HWND and control ID, records `BST_CHECKED` states before closing the window, and logs the values passed to installation.
- Existing installer logs are migrated to UTF-8 with BOM so Russian text displays correctly in Windows PowerShell.
- A real mouse-driven Install test against an isolated copy of genuine Discord Desktop resources passed: both consent checkboxes were clicked, Install was accepted, the official Vencord CLI completed, and MuteSync was enabled while unrelated settings were retained. The client executable was stubbed, so this does not validate client launch or a real Discord account.

## v0.1.0-alpha.4 (candidate)

- Replaced the hidden PowerShell/WinForms launcher with a native Win32 setup window. The setup GUI no longer depends on PowerShell, .NET WinForms, WebView2, or a separately installed runtime.
- Added `%TEMP%\MuteSync-Installer.log`, visible startup/action errors, panic logging, and verbose `--debug` diagnostics.
- Added embedded payload validation and runtime SHA256 verification for the official Vencord Installer CLI before it is executed.
- No Go server, database schema, invitation endpoint, or Vencord plugin changes.
- Install/update/repair/uninstall passed on a disposable copy of genuine Discord Desktop files on Windows 11; clean Windows 10 and separate clean Windows 11 OS testing remain before a public release.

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
