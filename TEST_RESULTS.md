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
- Full MuteSync install/update/repair/uninstall against the disposable Discord fixture is pending the final Alpha.4 payload build. Clean Windows 10 and Windows 11 machines are not available, so the clean-OS matrix remains unverified. Do not publish until the integration run is complete and reviewed.
