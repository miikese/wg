# Phase 10 launch load and recovery report

Passed on **2026-11-17**, runtime source **`d59a5b3`** in the Phase 10 recovery
history. The six workloads use current normal Go 1.26.11 binaries and public
account/character/mission/WebSocket APIs. Runtime files were verified against that
commit; the initial command's mistyped source annotation was corrected in the
metadata. Subsequent commits add tests/reporting, not different gameplay binaries.
The [sanitized machine-readable results](phase10-load-test.json) preserve timings,
metrics, independent reward proofs, binary/archive checksums and shutdown results.

## Workloads and durable results

| Workload | Humans | Reported duration | Result |
| --- | --- | --- | --- |
| Free roam | 100 | 60.015s after all joins | Zero disconnects, all 100 inputs acknowledged, 27,758 deltas, 277–278 per bot; 92.33% minimum declared 5Hz snapshot cadence. |
| First Delivery | 1 | 3.627s including provisioning | Reconnect preserved progress; three terminal retries; one success/receipt/drop, 100 XP and 25 coins. |
| Night Delivery queue | 2 | 3.914s including provisioning | Both reconnect and observe downing, pings and teamwork bonus; two successes/receipts/drops, 250 XP and 70 coins each. |
| Night Delivery invitation | 2 | 3.788s including provisioning | Addressed pairing and the same mechanics/rewards; two successes/receipts/drops, 250 XP and 70 coins each. |
| Night Delivery NPC | 1 | 33.545s including provisioning | Real 30-second fallback, reconnect/downing/ping/NPC/bonus observed; one human success/receipt/drop, 250 XP and 70 coins; no NPC account/run. |
| Operation Blackout | 20 | 15.664s including provisioning | Zero disconnects; all 20 observe power, breach and escape and receive 264 contribution, 700 XP, 350 coins and one drop each. |

Free roam received 2,858 clock samples with **0.945801ms maximum disagreement**;
all dawn/day/dusk/night events arrived (316/322/373/378 observations). The roaming
gateway uses an accelerated 20-second day; the mission gateway uses the default
24-minute day with its epoch set 21 minutes earlier for fresh night admission.

The group simulated **215 running ticks over 10.749702s = 20.000555Hz**, with
**3.816140ms maximum tick work** and 60.255674ms maximum scheduled tick gap.
It passes the unchanged production targets of at least 19Hz and maximum work
below 50ms. Work time and scheduler gap are separate measurements; this does not
claim every scheduled tick lands exactly 50ms after the previous one.

Independent PostgreSQL queries verify **26 new success runs, 26 unique receipts
and 26 cosmetic grants** across the five mission invocations. Character balances
match the frozen per-player reward amounts, rather than relying only on WS results.
Every workload cleans up world membership and upgraded sockets and leaves healthy
readiness. Both owned gateways exit zero; ports 18090/5432/6379 close after each.
Logs have no error-level records or write warnings; each gateway emits only the
expected warning about its ephemeral development signing key.

## Telemetry and capacity

Machine: Intel Celeron N4020, two physical/logical CPUs, 3.65GiB physical RAM,
Linux 6.11.0-26 x86-64. Gateway, bots, real embedded PostgreSQL 16 and embedded
Redis share the host; each Go command uses `GOMAXPROCS=2`. No competing test/lint
workload ran during measured acceptance. WS compression is enabled.

| Invocation | Sampled gateway peak RSS | Average gateway CPU cores | HTTP p95 histogram upper bound |
| --- | --- | --- | --- |
| Roaming 100 | 312.47MiB | 0.455 | 250ms |
| Solo | 63.49MiB | 0.044 | 250ms |
| Partner queue | 63.49MiB | 0.078 | 250ms |
| Partner invite | 66.70MiB | 0.078 | 250ms |
| NPC | 67.15MiB | 0.012 | 100ms |
| Group 20 | 106.44MiB | 0.214 | 250ms |

Prometheus is sampled every five seconds plus a final scrape (16/1/1/1/7/4 periodic
samples respectively). CPU/memory values cover the **gateway only**; PostgreSQL,
bots, OS and Redis overhead must also fit deployment capacity. CPU derives from
the process counter change over the whole bot invocation, including provisioning
and polling; RSS is the highest sampled value, not an OS-recorded instantaneous
peak. HTTP p95 uses bucket differences between first/final samples across ordinary
routes; it is an upper bound and excludes upgraded session duration.

**Dense-world capacity limit:** the world averaged approximately **18.94Hz** over
the roaming invocation including provisioning/polling, below its nominal 20Hz.
Its measured tick-work p99 falls in the 100–250ms histogram bucket; 102 of 1,566
ticks exceed 50ms, and five exceed 250ms. Connection, clock and snapshot acceptance
still pass, and movement remains capped per fixed server step. This small host
does not prove a guaranteed 20Hz world with 100 nearby players. Use a stronger
host or lower admission/zone population and remeasure before promising that
capacity. The separate 20-player mission meets its strict production target.

## Backup and restore

The production-format backup script creates a mode-0600 custom archive of the
owned development database, validates its catalog, restores into a new isolated
database with `--exit-on-error --single-transaction`, and compares counts and
sorted-row fingerprints for **all 22 public tables**. Every comparison matches;
the temporary restored database is removed. Existing development records are
preserved: workload accounts are fresh, while the backup includes earlier fixtures.

Archive size: 234,315 bytes. SHA-256:
`6c17fa357069eadc22456d55133654746a24356d474509832a4e618606f5d041`.
The database dump contains private test account/session data and stays in
gitignored local storage; only its checksum/count summary is committed.
Some social tables are empty in this fixture. Separate social transaction tests
cover nonempty vault/coin ledgers; this drill compares the actual database state.
Failed-dump testing also verifies that no partial published archive/temp file remains.

## Reproduction and limits

Install PostgreSQL 16+ `psql`, `pg_dump` and `pg_restore` locally, or extract the
distribution's `postgresql-client-16`/`libpq5` packages beneath `/tmp` without sudo
and set `PG_BIN` plus `LD_LIBRARY_PATH` to their extracted binary/library directories.
Run from the repo root with Go 1.26.11 available:

```sh
# Leave PG_BIN unset when the matching tools are already on PATH.
PHASE10_SOURCE_COMMIT="$(git rev-parse HEAD)" make launch-test
```

When using recovery metadata, obtain the runtime revision from that Git directory
instead of the old read-only normal HEAD. The harness builds its binaries, refuses
occupied ports 18090/5432/6379, owns/shuts down both gateways and dependencies,
creates fresh bot accounts and retains logs/reports/metrics under
`.devdata/phase10-load/`. It raises auth/API quotas to 10,000 **only on its local
development gateways** for provisioning; production defaults and abuse/cap rejection
are covered by independent limiter/socket/production-gateway integration tests.

This is a local normal-build functional/performance/recovery run, not a WAN/TLS
benchmark, prolonged soak, mobile/browser export test, failover test or external
penetration test. DNS/ACME/systemd/firewall and Docker image execution require a
deployment environment; Caddy configuration validation passes locally. Android
touch controls/signing/device acceptance and browser bearer authentication limits
are documented in [client-exports.md](client-exports.md). Follow
[deployment.md](deployment.md), [operations.md](operations.md),
[backups.md](backups.md) and [security.md](security.md) before public release.
