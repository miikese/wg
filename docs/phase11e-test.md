# Phase 11e collision acceptance

The hub uses the same `content/world.json` solid geometry for authoritative Go
movement, browser prediction/replay and procedural city rendering. Player intent
stays version-one `{move,seq}`; owner-only `self_position` accompanies world
publications even while blocked at a wall. The default player radius is 0.4 m
and hub speed remains 6 m/s.

## Automated checks

The checked-in `content/tests/collision_cases.json` fixture contains 48 cases with
fixed expected positions. Both Go and JavaScript check every step for penetration
and excess speed, covering circles, corners, rotated/thin boxes, door recesses,
wall sliding, bounds and normalized diagonal input. Content checks reject blocked
spawn/road/interaction approaches, invalid geometry and renderer-kind mismatches.
Additional tests cover live world movement/acknowledgments, idle-delta prediction
replay, cached wire encoding, bot stuck recovery, served modules and debug geometry.

All 95 browser unit cases, `make browser-test`, and CI golangci-lint 2.15.0 pass.
The normal world/protocol/launcher/realtime packages pass. The focused race suite
below passes all four packages, including 100 roaming bots, with no race reports.
The resumed collision benchmark measured 37.1 microseconds, 96 bytes and four
allocations per move while other builds were active on the Celeron N4020; this is
a busy-host diagnostic.

The bot package fails only the existing 20-player timing gate. Every participant
completes all stages with durable rewards and zero disconnects; the other bot
tests pass. At the initial collision milestone, timing acceptance remained pending:

| Run | Simulation Hz | Maximum work | Timing result |
| --- | --- | --- | --- |
| Current code, concurrent builds | 18.33 | 117.12 ms | fails |
| Current code, isolated bot package | 16.32 | 387.56 ms | fails |
| Pre-collision `1ca4275`, isolated 20-player test | 19.63 | 221.61 ms | fails |
| Current code, final isolated 20-player test | 16.65 | 345.21 ms | fails |

The gate still requires at least 19 Hz and at most 50 ms maximum work. The host
measured both CPUs saturated, 11–20 runnable processes and heavy swap traffic.
The baseline failure establishes a host timing limitation; it does not prove
identical performance between builds. Neither baseline nor current timing runs
count as passing acceptance, and no complete normal-suite pass is claimed.
Phase 11e was left in progress until this gate passed. The final passing run below resolves that status.

```sh
make browser-test
GOCACHE="$PWD/.gocache" GOMODCACHE="$PWD/.gomodcache" GOPATH="$PWD/.gopath" \
  go test -count=1 -p 1 ./server/internal/world ./server/internal/protocol \
  ./server/internal/launcher ./server/internal/bot ./server/internal/realtime
GOCACHE="$PWD/.gocache" GOMODCACHE="$PWD/.gomodcache" GOPATH="$PWD/.gopath" \
  go test -race -count=1 -p 1 ./server/internal/world ./server/internal/protocol \
  ./server/internal/bot ./server/internal/launcher \
  -run 'Collision|BlockedBot|WorldSelfPosition|HundredBots|PlayAssets|PlayContent'
```

## Live browser reproduction

Rebuild/restart the gateway after editing assets because Go embeds them. With
`make dev` running, execute:

```sh
BROWSER_PLAY_URL=http://127.0.0.1:8080 BROWSER_TEST_COLLISION=1 \
  BROWSER_TEST_SCREENSHOT=/tmp/mission-collision.png \
  node server/internal/launcher/web/play/tests/movement-smoke.mjs
```

On 2026-11-19 Chrome passed blocking on all four sides of `apartments_west`,
sliding along its east wall, walking into the door recess and stopping at its back
wall. Every observed authoritative position stayed outside solids; settled
prediction matched the server within 0.1 m. The **~ → Colliders** checkbox displayed
the shared footprints, and outgoing inputs retained only direction and sequence.

The check uses guest entry and software WebGL on this host. It verifies browser
behavior; it does not measure GPU/device performance. Public hub colliders are
cleared on private-house transfer. Shared room interiors, through-building paths,
player-to-player collision and native Godot collision prediction are outside this
phase.

For the broader two-tab gameplay regression on software WebGL, use the existing
Low rendering preference:

```sh
make browser-smoke BROWSER_PLAY_URL=http://127.0.0.1:8080 \
  BROWSER_TEST_QUALITY=low BROWSER_TEST_OUTPUT_DIR=.devdata/phase11e-gameplay
```

The smoke runner defaults to Medium and records the selected quality. Run browser
acceptance and strict operation timing sequentially after Go builds finish.

The complete Chrome 145 two-tab run passes at Low: account creation and mutual
visibility, movement and minimap/views, private home entry, equipment and presets,
public outfit visibility, friends/party invitations, zone/party/whisper chat,
solo reconnect/progress/rewards/privacy/cleanup and logout/re-entry with durable
rewards. Medium timed out in DevTools during the busy-host run; it is not accepted
by that attempt. The Low run records `passed:true` and the selected quality in
`.devdata/phase11e-gameplay/report.json`.

Local acceptance logs use `.devdata/phase11e-*`; temporary binaries/screenshots
use `/tmp/mission-phase11e-*`. Initial sandbox-listener and disk-quota failures
are environment failures, not passing checks. The Go build cache was cleared
before restarting the database-backed tests.


## Final 20-player timing acceptance — 2026-11-19

After the jump continuation, an isolated normal-build run with two Go execution
threads passes the original timing gate without changing its thresholds:

```sh
GOMAXPROCS=2 go test -p 1 ./server/internal/bot \
  -run '^TestOperationBlackoutBots/20$' -count=1 -timeout=5m -v
```

| Metric | Observed |
| --- | --- |
| Simulation frequency | 20.0013 Hz |
| Maximum tick work | 17.9863 ms |
| Maximum observed tick gap | 83.9644 ms |
| Running ticks / simulation seconds | 228 / 11.3993 |
| Disconnects | 0 |
| Rewards per player | 700 XP, 350 coins, solar_halo |

All 20 humans complete power, breach and escape, receive their durable rewards,
and pass the existing SQL checks for contributions, unique receipts and item
ownership. The exact parent/20-player test exits zero in 31.769 seconds. Runtime
source is the committed jump continuation ending at `de4855d`; the new browser
acceptance harness does not alter server simulation.

The gate requires at least 19 Hz and less than 50 ms maximum work. The observed
maximum gap is reported separately. Prior failed measurements above remain
historical evidence; this passing run completes Phase 11e's remaining timing
requirement. Local evidence: `/tmp/mission-final-group-timing.log` and
`/tmp/mission-final-group-summary.json`.
