# Test results

| Check | Result |
| --- | --- |
| Go race-enabled integration test | Passed on Linux. Three synthetic accounts exercised WebSocket fan-out, missed-event replay, duplicate no-op suppression, independent initiators, group isolation, one-time invitation and password validation, delivery receipts, personal exceptions, manual confirmation, rename stability, device revocation and query of a reopened SQLite backup. |
| Web JavaScript | Passed syntax check with Node 24. |
| Vencord source build | `pnpm install --frozen-lockfile`, `pnpm build --dev` and `pnpm test:ts` passed on Linux for the pinned Vencord commit with Mute Sync loaded as a user plugin. |
| Deployment smoke | The standalone Linux binary served `/healthz` and the dashboard. The Docker image built and passed the container health endpoint. Compose configuration parsed. The systemd service and public TLS setup were not deployed. |
| Server idle measurement | 10,356 KiB (about 10.1 MiB) RSS. Zero process CPU ticks over a 10-second sample on Linux AMD64, with no clients connected and a new SQLite database, before the Go patch-level upgrade. |
| Live Discord | Pending. No Windows Discord Desktop instance, live OAuth2 app credentials or consenting test accounts were used. |
| Additional performance | Plugin overhead, active server resource usage, 24-hour traffic, delivery latency and leak tests are unmeasured. |

Reproduce the software tests with `make test`. The WebSocket tests exercise the actual Go server with controlled test identities. They do not exercise Discord or its voice engine.


## v0.1.0-alpha.1

The direct WSS protocol passed its integration test with two synthetic accounts. The test covers old schema migration, scoped pairing, wrong-account and wrong-origin rejection, a confirmed durable mutation, peer delivery and invalidation of a replaced code. Setup directory-swap tests cover failure rollback, backup, restore and settings preservation. The audio probe requires an installed test client and a consenting voice participant.

## v0.1.0-alpha.2

- The race-enabled Go suite exercises three synthetic TLS WebSocket clients, independent mute sources, stale duplicate operation replay, personal exclusions, delivery receipts, reconnect with a cursor after a SQLite-backed server restart, account and group isolation, invitation redemption and backup.
- Installer swap tests cover initial staging, upgrade over Alpha.1, preservation of the original build and settings, rollback after an invalid replacement, and restore. This is a filesystem fixture.
- The release packaging command builds and type-checks pinned Vencord and builds Windows AMD64 and Linux AMD64/ARM64 servers.
- Live Discord, audible mute state, real OAuth2, and Vencord installation over a user's running Discord are not covered by the synthetic tests.

## v0.1.0-alpha.3 All-in-One candidate

The Go suite covers dashboard invitation authorization, origin checks, one-time redemption, immutable member-role issuance and settings merge. The corresponding source archive includes the pinned Vencord source, official Installer source and both GPL notices.

Clean Windows 10 and Windows 11 with an actual Discord installation are the release gate for Install, Update, Repair and Uninstall. Filesystem tests and an executable smoke test on the available Windows 11 host cannot establish those results. Keep the draft unpublished pending that matrix.

## v0.1.0-alpha.4 installer fix

- Root cause class: Alpha.3 delegated the entire user interface to a hidden PowerShell/WinForms child process. PowerShell launch/WinForms startup errors were captured only as a process exit error; successful exit with an empty/malformed selection was silently ignored. No diagnostic log was created. This made UI failures indistinguishable from a no-op on systems where the external GUI host could not start.
- Replaced the external GUI host with native Win32 controls in the self-contained Go PE. The UI smoke test created all four action buttons and both consent controls on the available Windows 11 host (build 26300); the executable reports `PE32+ x86-64`, GUI subsystem, with no CLR runtime header.
- The official Vencord Installer CLI v1.5.2 was launched on the Windows 11 host with `--help`; its PE imports only `kernel32.dll`, and its pinned SHA256 matched. A genuine Discord Desktop app directory was copied to a temporary fixture; official CLI install and uninstall both patched/restored that disposable copy successfully. The user's working Discord directory was not touched.
- Installer diagnostic log creation and native control construction passed on Windows. Installer settings/swap tests cross-compiled and ran on the Windows host.
- Full MuteSync install/update/repair/uninstall passed on a disposable copy of genuine Discord Desktop Stable `app-1.0.9270` files on the Windows 11 build 26300 host. The test verified the official Vencord patcher, embedded Mute Sync renderer marker, enabled plugin setting, preservation of unrelated plugin settings, and removal/restore on uninstall. The test does not start the copied Discord client or sign in to Discord.
- The Alpha.4 EXE passed native window visibility/control creation, `--debug` payload validation, and installer log checks on that Windows 11 host. Alpha.3's actual EXE was observed running with its hidden PowerShell child and no main window handle; its `--verify-ui` branch only instantiated controls and therefore did not test window visibility.
- Windows 10 and a separate clean Windows 11 installation were unavailable. The install test used an isolated Discord copy and temporary Vencord settings, not a clean OS. Live Discord account/auth/audio behavior and client launch remain unverified. Do not publish until a clean Windows 10/11 installation matrix is completed.


## v0.1.0-alpha.5 checkbox fix

- Root cause: the Alpha.4 Install handler destroyed the setup window and only then read checkbox states from their HWNDs. Those handles were no longer valid, so `BM_GETCHECK` yielded the default unchecked state and installation aborted. The handler also accepted commands by control ID without validating their source HWND/`BN_CLICKED` notification.
- The Alpha.5 native Win32 controls use `BS_AUTOCHECKBOX`; Install, Update and Repair start disabled. The handler validates `WM_COMMAND` source HWND, ID and `BN_CLICKED`, reads `BM_GETCHECK == BST_CHECKED` while the parent still exists, captures both booleans before destroying the window, and passes the captured values to installation.
- Real interactive test: physically clicked both checkboxes and Install with mouse input against the Alpha.5 EXE. Installer log recorded both checkbox transitions, accepted Install with both confirmations true, launched the SHA256-verified official Vencord Installer CLI successfully, verified the Vencord patcher, enabled the MuteSync plugin, preserved unrelated settings and completed. The fixture used a copy of genuine Discord Desktop Stable `app-1.0.9270` resources and isolated temporary user directories. Read-back confirmed the enabled plugin setting and staged renderer payload.
- Russian log encoding: began with a UTF-8 Alpha.4 log without BOM; Alpha.5 retained its Russian text, migrated the file to UTF-8 with BOM, and wrote/read back the Russian startup text correctly.
- Scope: the fixture's Discord executable was replaced with a no-op stub to prevent opening a real user session. This validates installation into an isolated genuine Discord resource tree, not launching Discord, logging in, audio behavior, or real account integration. The host is Windows 11 build 26300; clean Windows 10 and clean Windows 11 installation testing remain outstanding. The working Discord profile and hosted server were not changed.
- Installer EXE is self-contained and x64 GUI. Tests do not establish Authenticode trust, Windows 10 compatibility, or client runtime behavior. Keep the release as a draft pending clean OS and live-client checks.


## v0.1.0-alpha.6 connection diagnostics and installer fix

- `make test` (Go race suite, web syntax and invitation test), `go vet ./...`, Vencord production-source build and `pnpm test:ts` passed. Package SHA256 checks passed.
- Windows 11 build 26300 integration passed against a disposable copy of genuine Discord Stable resources: started with an empty `Vencord/dist`, installed Vencord and MuteSync, updated, repaired and uninstalled; the Vencord loader and MuteSync settings were verified, unrelated settings were preserved, and the fixture was restored. First run exposed a missing loader-ownership marker; the candidate includes the fix and the full rerun passed.
- Read-only inspection of the installed Alpha.5 patcher bundle confirmed the `MuteSync` `sealPairing` and `unsealPairing` native exports were bundled. This does not prove those handlers successfully executed in the user's renderer.
- Live successful pairing and restore after a Discord restart: pending. This requires the user's valid short-lived group code and consent to exercise the live session. No synthetic code is represented as an authenticated test.
- Added safe stage diagnostics that exclude pairing credentials, Discord IDs, cookies and passwords. Run diagnostics probes a random temporary encrypted pairing record and deletes it; the SafeStorage probe is an in-memory non-secret sentinel.
- Hosted server was not changed.
