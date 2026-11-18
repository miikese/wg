# Phase 7 Operation Blackout load verification

On 2026-11-17, 20 public-API bots completed Operation Blackout against an isolated
current-build gateway. All players observed power, breach, and escape, received
input acknowledgments and committed rewards, and stayed connected. Measured
simulation cadence was 19.99997 Hz, meeting the 20 Hz target on a two-CPU budget.

Source was recovery commit `8a696fe`, descended from Phase 6 completion `effbe74`.
The machine has two Intel Celeron N4020 logical CPUs; Go 1.22.2 gateway and bots
both used `GOMAXPROCS=2`. Gateway, bots, real embedded PostgreSQL 16, and embedded
Redis shared those two CPUs. Binaries were built before startup. No compilation,
lint, or other tests competed during the operation. Docker was not required.

The gateway ran from 19:04:58 to 19:05:15 UTC on port 18087, with development
embedded dependencies on 5432/6379, `AUTH_RATE_LIMIT=10000`, the default 24-minute
day, and `WORLD_EPOCH=2026-11-17T18:43:58Z` to admit the operation during night.
Default mission/world/item/house content was unchanged. All bots used negotiated
WebSocket compression, created fresh accounts and owned characters, joined the
hub, and then entered the same 20-player private operation. They used a 20 Hz direction
input timer bounded to four unacknowledged inputs; mission state publishes at
5 Hz plus lifecycle/objective events, with compact objective progress referencing
the graph from the authenticated board. After every player observes committed
success, bots drain expected stale-command replies and require cleanup on every
socket before closing; missing membership during gameplay still fails acceptance.

| Metric | Result |
| --- | --- |
| Human players / squads | 20 / 5 squads of 4 |
| Bot duration, including provisioning/lobby/cleanup | 16.3399 seconds |
| Measured running simulation | 215 ticks / 10.7500 seconds |
| Measured simulation cadence | 19.99997 Hz |
| Maximum scheduled running tick gap | 55.8974 ms |
| Maximum movement/objective/publication tick work | 4.2426 ms |
| Unexpected disconnects | 0 |
| Players observing all three stages and acknowledged input | 20 |
| Inputs sent per player | 209–217 |
| Last acknowledged sequence per player | 207–215 |
| Mission snapshots observed per player | 81 |
| Four simultaneous district requirements | 5 players in each for 3.2 seconds |
| Distinct contributors required for each role task | 5 |
| Final contribution per player | 264 points |
| XP / coins per player | 700 / 350 |
| Durable success runs / reward receipts / cosmetic grants | 20 / 20 / 20 |
| Public memberships before / after | 0 / 0 |
| Bot / gateway exit codes | 0 / 0 |
| Owned gateway/PostgreSQL/Redis ports after shutdown | all closed |

Contribution is 64 successful simultaneous hold ticks plus 100 for a distinct
role task and 100 for extraction. The content cap is 200 rewarded points, added
to 500 XP and 150 coins. A separate read-only PostgreSQL query after bot completion
verified every run's success, unique receipt, character totals, and `solar_halo`
inventory entry. Service integration tests exercise differing per-player scores,
atomic last-player rollback, concurrent retries, and unchanged receipts after
restart/retry; bot integration also covers minimum and partial squad rosters.

Cadence counts actual running ticks from briefing completion through the final
participant's extraction. It excludes provisioning, lobby, briefing, reward
settlement, and cleanup. Work measures each simulation tick including periodic
snapshot generation/publication; it excludes database settlement and interaction
commands between ticks. The observed maximum scheduled gap shows ordinary
scheduler jitter around the fixed 50 ms interval. Acceptance requires at least
19 measured Hz, maximum simulation work below 50 ms, every player's input/stage
observations and rewards, and zero disconnects. The operation completed in about
10.75 running seconds; its separate 15-minute failure boundary is tested with server
time advancement rather than a 15-minute idle load.

Readiness returned HTTP 200 with PostgreSQL and Redis `ok`. The gateway log
contains only the expected ephemeral-development-key startup warning, with no
error entries or socket-write warnings. SIGINT shut down the gateway cleanly.
Raw local artifacts are `.devdata/phase7-live-bot-report.json`,
`.devdata/phase7-live-bot.log`, `.devdata/phase7-live-gateway.log`, and
`.devdata/phase7-live-metadata.json`; this report preserves their results in Git.
Earlier failed lobby/fan-out, bot-order, and instrumented transport checks remain recorded in
`docs/progress.md` and are not acceptance evidence.

Reproduce from the repository root with the owned ports free:

```sh
GOCACHE="$PWD/.gocache" GOMODCACHE="$PWD/.gomodcache" GOPATH="$PWD/.gopath" \
  go build -p 1 -o /tmp/mission-phase7-gateway ./server/cmd/gateway
GOCACHE="$PWD/.gocache" GOMODCACHE="$PWD/.gomodcache" GOPATH="$PWD/.gopath" \
  go build -p 1 -o /tmp/mission-phase7-bot ./server/cmd/bot
BLACKOUT_EPOCH=$(date -u -d '21 minutes ago' +%Y-%m-%dT%H:%M:%SZ)
GOMAXPROCS=2 APP_ENV=development DEV_EMBEDDED_DEPS=true \
  HTTP_ADDR=127.0.0.1:18087 AUTH_RATE_LIMIT=10000 WORLD_DAY_LENGTH=24m \
  WORLD_EPOCH="$BLACKOUT_EPOCH" /tmp/mission-phase7-gateway
# After readiness succeeds, in another terminal:
GOMAXPROCS=2 BOT_URL=http://127.0.0.1:18087 BOT_MISSION=operation_blackout \
  BOT_GROUP=true BOT_COUNT=20 BOT_DURATION=120s BOT_COMPRESSION=true \
  /tmp/mission-phase7-bot
```

Stop the gateway with SIGINT after the bot exits. Every run leaves fresh local
development accounts and durable mission receipts in the preserved database.
Run the Docker-free checks with `GOFLAGS='-p=1 -count=1' make test` and
`go test -race -count=1 -p 1 -timeout 30m ./...`, using the repository-local caches as in the
Makefile. The longer package deadline covers repeated race-instrumented PostgreSQL
archive unpacking on this machine; the default 10-minute deadline expired during
fixture setup. Race-tagged bot integration retains every gameplay/connection/durable reward
assertion while recording timing without enforcing production thresholds, because
race instrumentation changes CPU and scheduler costs. Normal tests and the CLI
always enforce the strict load targets. Final suite and lint status is recorded
in `docs/progress.md`.

The initial pre-correction live run from `193523b` measured 19.9997 Hz and
47.4757 ms maximum tick work. The subsequent compact-transport/bounded-input run
from `7244639` measured 19.9999 Hz and 8.6050 ms maximum tick work. The refreshed
run above also verifies the terminal-command ordering correction from `6224101`.
Earlier raw artifacts are preserved locally as `.devdata/phase7-initial-live-*`
and `.devdata/phase7-pre-cleanup-live-*`.
