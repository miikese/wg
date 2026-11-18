# Phase 2 load verification

On 2026-11-17, a current-build gateway and 100 public-API bots passed an isolated
60-second wandering workload. Every bot stayed connected and received input
acknowledgments; the maximum disagreement between server clock observations was
0.759 ms, below the 2 ms acceptance limit. All four time events were observed.

The machine has two Intel Celeron N4020 logical CPUs, approximately 3.65 GiB RAM,
and Go 1.22.2 on Linux amd64. Gateway, bots, real embedded PostgreSQL 16, and
embedded Redis shared this machine. No compilation, lint, or other test workload
ran during the measured interval. Source was recovery commit `58cd289`, based on
normal repository HEAD `d3587df`.

The gateway used development mode, its own embedded dependencies, port 18084,
`AUTH_RATE_LIMIT=10000`, `WORLD_DAY_LENGTH=20s`, and the unchanged
`content/world.json` hub: 20 Hz configured simulation, 5 Hz declared snapshot
publication, 64-unit interest radius, and dense initial spawn at the origin.
WebSocket compression was disabled. All bots registered, logged in, created their
owned characters, and joined before the workload timer started.

| Metric | Result |
| --- | --- |
| Simultaneously joined bots | 100 |
| Requested / measured workload | 60 s / 60.145 s |
| Unexpected disconnects | 0 |
| Bots with acknowledged inputs | 100 |
| Measured deltas | 25,045 |
| Deltas per bot | 250–251 |
| Minimum declared publication cadence delivered | 83.33% |
| Clock observations, including provisioning | 3,182 |
| Maximum clock disagreement | 0.758545 ms |
| Dawn / day / dusk / night event observations | 367 / 371 / 426 / 431 |
| Bot / gateway exit code | 0 / 0 |
| Remaining memberships after bot exit | 0 |

Delta counts exclude the initial snapshots and provisioning interval. Clock and
event counts include observations collected while earlier bots waited for the
remaining accounts to join; they are client observations, not unique transitions.
Clock disagreement compares the epoch reconstructed from each observation's
server timestamp, day, fraction, and day length. It measures server consistency,
not network latency or the quality of future client rendering.

Delivered updates averaged approximately 4.17–4.18 Hz, below the declared 5 Hz.
The final live run exceeded the 75% warning threshold and emitted no cadence
warning. Earlier integration runs fell below that threshold and their warnings
and failed stability runs remain recorded in `docs/progress.md`. As ADR-010
specifies, cadence is a visible machine limitation; socket/protocol/I/O errors,
missing acknowledgments, insufficient clock observations, or clock disagreement
above 2 ms fail acceptance. No publication-rate tuning was performed for this
final run. Fixed-step movement can slow when CPU pressure causes missed ticks;
this report does not establish sustained 20 Hz performance on this machine.

Before provisioning, `/readyz` returned HTTP 200 with both dependencies `ok`,
and `/debug/world` returned HTTP 200. The read-only state showed zero members
before and after the workload. SIGINT stopped the gateway successfully and
released its owned ports 18084, 5432, and 6379.

Gateway logs contain the expected ephemeral-development-key startup warning and
16 broken-pipe write warnings during deliberate bot cancellation/closure, from
15:19:16.742 to 15:19:16.808 UTC, after the 60-second timer expired at approximately
15:19:16.636 UTC. No gateway write warnings occurred earlier and no error-level
entries occurred. The bot uses immediate socket closure at workload cancellation;
these teardown warnings did not interrupt the measured workload or prevent
membership cleanup.

Full `go test -p 1 ./...` and `go test -race -p 1 ./...` suites passed sequentially
with repository-local Go caches, including the separate 100-bot, 12-second
integration using the default 24-minute day. `make lint` passed with the exact CI
`golangci-lint` v1.61.0, formatting, and vet. Docker is unavailable here, so an
image build was not run; the runtime image includes the required world JSON.

Reproduce on a development gateway from the repository root, with the ports free
and embedded data preserved:

```sh
GOCACHE="$PWD/.gocache" GOMODCACHE="$PWD/.gomodcache" GOPATH="$PWD/.gopath" \
  go build -p 1 -o /tmp/mission-phase2-gateway ./server/cmd/gateway
GOCACHE="$PWD/.gocache" GOMODCACHE="$PWD/.gomodcache" GOPATH="$PWD/.gopath" \
  go build -p 1 -o /tmp/mission-phase2-bot ./server/cmd/bot
APP_ENV=development DEV_EMBEDDED_DEPS=true HTTP_ADDR=127.0.0.1:18084 \
  AUTH_RATE_LIMIT=10000 WORLD_DAY_LENGTH=20s /tmp/mission-phase2-gateway
# After readiness succeeds, in another terminal:
BOT_URL=http://127.0.0.1:18084 BOT_COUNT=100 BOT_DURATION=60s \
  BOT_COMPRESSION=false /tmp/mission-phase2-bot
```

Stop the gateway after the bot command exits. Each run leaves fresh development
accounts in the local database. Local raw artifacts for this run are
`.devdata/phase2-final-bot-report.json`, `.devdata/phase2-final-bot.log`,
`.devdata/phase2-final-gateway.log`, and
`.devdata/phase2-final-live-metadata.json`; this committed report preserves the
results independently of those gitignored files.
