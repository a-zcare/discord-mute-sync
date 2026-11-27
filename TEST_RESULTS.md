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
