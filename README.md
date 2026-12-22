# Project Mission

Project Mission is a server-authoritative, open-world multiplayer mission game with a Go backend and a Godot 4 client. Development follows the phase plan in [`docs/phases.md`](docs/phases.md); resumable status lives in [`docs/progress.md`](docs/progress.md).

Phase 10 adds strict client JSON, shared API quotas, atomic socket caps, and
explicit trusted proxy handling. See the [security review](docs/security.md) and
the environment settings in [`.env.example`](.env.example).

## Browser playtest (Phase 11)

Phase 11b uses the locally vendored Three.js 0.160.1 module and its MIT license
under `server/internal/launcher/web/play/vendor/`, embedded with the browser assets.

Run `GOCACHE="$PWD/.gocache" make dev`, then open
[http://localhost:8080/play](http://localhost:8080/play), or choose **Play in your
browser** on the launcher. No client install, CDN, downloaded art or npm packages
are needed. The WebGL client draws a low-poly 3D town with a top-down toggle,
using the real gateway APIs and authoritative world, houses and mission instances.

To play with two tabs:

1. Open `/play` in two browser tabs (or two windows side by side).
2. Choose **Create an account** in each, using different email addresses and
   passwords of 12–128 bytes. Create distinct character names of 3–24 letters,
   numbers, underscores or hyphens. Existing accounts can log in and select
   **Enter town**. Each account owns one character; tokens stay in that tab's
   memory, so reloading requires login.
3. Both characters spawn at the shared town entrance. Click a world's canvas and
   use **WASD / arrow keys** to move relative to the camera; the other tab sees you
   nearby. Press **Space** to jump. **Drag** to orbit, **scroll** to zoom, and **V** to toggle the top-down
   view (north stays up). **Quality** selects Low, Medium or High; Medium is the
   default and only High enables shadows. WebGL must be available.
   A background/unfocused tab stops movement. The minimap shows nearby
   players/destinations, and the sky/clock follows server day/night.
   Remote characters interpolate position and facing with a 100 ms delay; stale
   observations freeze until server feedback resumes.
   Buildings and solid props block movement and allow wall sliding. Press **~**
   and enable **Colliders** to inspect their collision outlines.
4. At the mint **Home** marker, press **H** to enter. Press **E** near the purple
   mirror, equip/unequip owned items, and save/load one of five presets. Close
   the panel with **Esc**, then press **H** at the exit. The other tab sees your
   confirmed outfit outside. **Home** also offers character-ID visitor invitations.
5. Press **M**, choose **Start solo mission** under **First Delivery**, then
   **Ready**. Walk to each amber checkpoint and press **E** to collect/deliver;
   return to dispatch to finish. The result shows committed XP, coins and drops.
   Choose **Return to town**. Other players cannot see your private solo instance.
6. Press **F** in each tab. Copy the recipient's **social ID** to send a friend
   request and accept it in the recipient's panel. Create a party, send a party
   invite and accept it there. Chat using **Zone**, **Party** or **Whisper**; whisper
   targets use social IDs. Character IDs are for home and partner-mission invites.
7. At server night, the mission board also offers **Night Delivery** (queue or
   character-ID invitation; both humans press Ready, or an NPC joins a ready
   solo queue after 30 seconds) and **Operation Blackout** (8–20 real players,
   shared run ID). Use **R** to revive and **P** to ping. Two tabs can play the
   partner mission; a group requires its full roster.

Use **How to play** for controls and role coordination. To watch a fast day/night
cycle, stop the gateway and run `WORLD_DAY_LENGTH=20s GOCACHE="$PWD/.gocache" make dev`.
The default day is 24 minutes. Solid hub geometry, roads and movement rules come
from `WORLD_CONTENT_PATH` (default `content/world.json`), shared by server collision
and browser rendering/prediction. The mission-board marker comes from
`BROWSER_HUB_CONTENT_PATH` (default `content/client_hub.json`). The native Godot browser export is
still separate; this HTML client supplies its own documented browser handshake.

Run `make browser-test` with Node 22+ for model/syntax checks. With `make dev`
already running and Chrome available, `make browser-smoke` drives two actual
headless browser tabs through accounts, movement, home/wardrobe, social/chat and
solo rewards. Set `BROWSER=/path/to/chrome` or `BROWSER_PLAY_URL` if needed.
Reports/screenshots are saved under `.devdata/phase11-browser/`.
Verified cases and focused clock/night/layout reproduction are in
[`docs/phase11-browser-test.md`](docs/phase11-browser-test.md).
Collision acceptance and reproduction are in
[`docs/phase11e-test.md`](docs/phase11e-test.md).

The five shared buildings now have furnished interiors: clothing racks and a
wardrobe mirror, a mission briefing table, cafe seating and coffee equipment,
and apartment lounges. Walk through the sliding doors. Press **E** at the store
mirror to change owned outfits or at the briefing table to open the mission
board. Near a chair or sofa, **E** sits; press **E** again, move, or jump to stand.
Phone **Use** and controller **A / Cross** perform the same nearby action.
Other players see the confirmed seated pose, and each sofa has two independent
seats. Reconnect, leaving the world or entering a mission releases your seat.
Private-home wardrobe and invitation rules continue to apply.

Furniture placement, colours, collision and interaction anchors come from
`content/interiors/*.json`, referenced by the building definitions. Restart the
gateway after changing content or embedded browser assets. Reproduction and
validation are documented in [`docs/phase11g-test.md`](docs/phase11g-test.md).
The 30 FPS target still needs measurement on actual graphics hardware.

Jump with **Space** on keyboard (browser and native Godot), the phone **Jump**
button, or **right-stick click / R3** on a standard browser controller. Release
and press again to jump again. Jumping works in town, private homes and running
missions; nearby players see the server-controlled takeoff and landing. Chat and
menus suppress jumps. Authored speed/gravity produce a 0.9 m jump and retain wall
collision and the normal horizontal speed cap.

With the gateway running, `node server/internal/launcher/web/play/tests/jump-smoke.mjs`
checks two browser guests, keyboard/touch/controller jumps, chat focus, solo missions
and private homes. Results are saved in `.devdata/jump-browser/`.

The [movement and multitouch acceptance guide](docs/controls-acceptance.md) covers
uninterrupted held controls and jumping with a second finger while moving, plus
optional hardware GPU checks. Low quality starts at full 3D resolution and
adjusts down to 70% under load, recovering gradually when rendering is stable.
HUD text keeps its normal resolution.

## Architecture and launch

```mermaid
flowchart LR
    Client[Godot native client] -->|HTTPS accounts / WSS intent| Caddy[Caddy TLS proxy]
    Caddy --> Gateway[Go gateway: JWT, validation, quotas]
    Gateway --> World[Authoritative 20 Hz world and homes]
    Gateway --> Missions[Private solo / partner / group ticks]
    World -->|nearby snapshots / clock| Gateway
    Missions -->|progress / rewards| Gateway
    Gateway --> PG[(PostgreSQL: accounts, inventory, social, receipts)]
    Gateway --> Redis[(Redis: quotas, presence, private chat)]
    Content[Validated JSON content] --> World
    Content --> Missions
    Monitor[Private Prometheus] -->|local metrics| Gateway
    PG --> Backup[Encrypted off-host backups]
```

One gateway owns the world; PostgreSQL preserves durable state and Redis carries
ephemeral social/limiter state. Inputs are directions/actions and the server assigns
positions, inventory and rewards. World and mission movement tick at 20 Hz; default
snapshots publish at 5 Hz. The embedded `/play` browser client authenticates through
the documented version-one subprotocol handshake.

For launch, follow the [VPS/Caddy/TLS deployment](docs/deployment.md),
[metrics and JSON logs](docs/operations.md), [backup/restore procedure](docs/backups.md),
[Android/web export notes](docs/client-exports.md), and
[full load-test report](docs/phase10-load-test.md). Production keeps dependencies,
gateway and metrics private and sets real environment-managed secrets. The Compose
configuration below is for development.

## Prerequisites

- Go 1.26.11+
- Optional: Docker with the Compose plugin
- Optional: `golangci-lint`

## Start locally without Docker

The default development command starts embedded PostgreSQL 16 and Redis, applies the embedded SQL migrations, then runs the gateway:

```sh
make dev
```

Embedded data is stored in the gitignored `.devdata/` directory. The development credentials are `mission` for the PostgreSQL user, password, and database. Open [http://localhost:8080](http://localhost:8080) for the launcher, or inspect the operational endpoints:

```sh
curl http://localhost:8080/healthz
curl http://localhost:8080/readyz
curl http://localhost:8080/api/status
```

PostgreSQL listens on `localhost:5432`, Redis on `localhost:6379`, and the gateway on `localhost:8080`. Embedded dependencies are enabled only when both `APP_ENV=development` and `DEV_EMBEDDED_DEPS=true`; `make dev` supplies those flags.

## Start with Docker Compose

```sh
make up
```

When Docker Compose is unavailable, `make up` exits successfully with a pointer to `make dev`. Otherwise, stop the stack with `make down` and follow gateway logs with `make logs`.

Development credentials are local-only; use environment-managed secrets outside local development.

## Development checks

All Go commands use repository-local Go caches through the Makefile. Tests do not require Docker; integration packages can use the shared embedded dependency harness in `server/internal/testutil`.

```sh
make fmt
make lint
make test
make security-check
# Full race checks use isolated embedded fixtures and can take several minutes per package.
go test -race -p 1 -timeout 30m ./...
```

CI pins Go 1.26.11, golangci-lint 2.15.0, and govulncheck 1.1.4. Race packages run sequentially with a 30-minute package timeout for the embedded integration fixtures. Patched launch dependencies require Go 1.26; automatic Go toolchain selection downloads the pinned compiler when needed. `make security-check` also builds its scanner with the repository's selected compiler so older system Go installations can scan the current dependencies. Configuration is environment-driven; see [`.env.example`](.env.example). The gateway handles SIGINT/SIGTERM and drains HTTP requests before closing PostgreSQL and Redis clients.

## Social systems (Phase 8)

The authenticated WebSocket supports friendships, Redis presence, parties of four, family ranks/invites, private coin vaults, an XP family leaderboard, block/mute/report, and zone/party/family/whisper chat. Use player UUIDs for social targets; world and mission messages use character UUIDs. Full action fields, responses, permissions, and errors are in [`docs/protocol.md`](docs/protocol.md#social-systems-phase-8-additive-version-1).

After joining a zone, send `{"version":1,"type":"social","social":{"action":"list"}}` to read your public social ID and private state. Poll this action for invitations/presence. To chat, send `{"version":1,"type":"social","social":{"action":"chat","channel":"zone","text":"Hello town!"}}`. House zone chat stays inside that instance; party/family chat works across instances. Chat is live only; offline whispers and replay/history are not stored.

Social limits, lease/heartbeat intervals, family capacity/base placeholder, and profanity vocabulary are data-driven in [`content/social.json`](content/social.json), configured by `SOCIAL_CONTENT_PATH`. The shipped whole-word profanity vocabulary is empty; add operator-selected words or inject the fail-closed `social.Filter` hook. Reports persist private reasons for moderation without automatic penalties. Families expose a base asset placeholder; vaults hold coins. Deposits are available to members; boss/captain withdrawals and UUID retry keys protect transactional balances. Parties/families survive disconnects; presence expires automatically after a crash.

Docker-free unit/integration checks cover every social action, concurrent capacity/withdrawals/retries, rollback/coin conservation, chat privacy/filtering, shared limits, presence leases, private house routing, reconnect, and gateway shutdown:

```sh
GOFLAGS='-p=1' make test
GOCACHE="$PWD/.gocache" GOMODCACHE="$PWD/.gomodcache" GOPATH="$PWD/.gopath" \
  go test -race -p 1 -timeout 30m ./...
```

Sequential checks avoid competing embedded fixtures and load tests on small machines. The longer race deadline accommodates PostgreSQL archive extraction under instrumentation; gameplay and production load-test thresholds remain unchanged.

## Accounts and characters (Phase 1)

Register and log in against the running development gateway:

```sh
curl -sS http://localhost:8080/api/v1/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"player@example.com","password":"correct horse battery"}'
curl -sS http://localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"player@example.com","password":"correct horse battery"}'
```

Copy the returned access token to create and list your character:

```sh
curl -sS http://localhost:8080/api/v1/characters \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <access_token>' \
  -d '{"name":"NightRunner"}'
curl -sS http://localhost:8080/api/v1/characters \
  -H 'Authorization: Bearer <access_token>'
```

Use `POST /api/v1/auth/refresh` or `POST /api/v1/auth/logout` with `{"refresh_token":"<refresh_token>"}`. Refresh rotates both tokens; reuse of an old refresh token revokes its session family. Serialize refresh requests and log in again if a refresh response is lost. Logout revokes refresh tokens; access tokens expire naturally. Each account owns one character, with server-assigned level 1, XP 0, and coins 0. The full contract, errors, validation, and limits are in [`docs/protocol.md`](docs/protocol.md).

Passwords use salted Argon2id hashes. `JWT_SECRET` must be at least 32 bytes outside development; set it through your environment or secret manager. When unset in development, the gateway generates an ephemeral key and warns at startup; restarting invalidates existing JWTs. Set a stable local secret if you want sessions to survive development restarts. Tokens default to 15 minutes for access and 30 days for refresh. Authentication defaults to 10 requests per direct connection IP per minute, shared in Redis. The limiter ignores forwarding headers and returns 503 if Redis is unavailable. `AUTH_PASSWORD_WORKERS` bounds password-hashing memory use. See `.env.example` for the available settings.

Embedded development applies migrations automatically. For external PostgreSQL, apply them before starting the gateway; these commands do not require Docker:

```sh
DATABASE_URL='postgres://mission:mission@localhost:5432/mission?sslmode=disable' make migrate
# Roll back the newest migration (destructive to its tables/data):
DATABASE_URL='postgres://mission:mission@localhost:5432/mission?sslmode=disable' make migrate-down
```

Account integration tests use real embedded PostgreSQL and Redis through the shared harness. They cover registration/login/character creation, ownership, duplicate names and emails, token rotation/replay/logout, concurrent refresh, rate limiting, and dependency failures. Migration tests verify up/down/up and schema defaults. `go test -race ./...` runs the CI race checks (use the Makefile's cache variables if needed on restricted machines).

## Realtime world and day/night (Phase 2)

The authenticated endpoint is `GET /api/v1/ws`, with the access JWT in `Authorization: Bearer <token>`. Create a character first, then send `{"version":1,"type":"join_zone","zone_id":"hub"}`. Send direction inputs at 20 Hz with increasing sequences; the server assigns positions, caps movement speed, and sends snapshots plus nearby-entity deltas. Movement runs at 20 Hz; network updates use the zone's declared `snapshot_hz` (default 5 Hz). The complete message contract is in [`docs/protocol.md`](docs/protocol.md).

Zone spawn, bounds, speed, capacity, snapshot cadence, and spatial interest settings are data-driven in [`content/world.json`](content/world.json), selected with `WORLD_CONTENT_PATH`. The shared world clock defaults to a 24-minute day and UTC epoch `2026-01-01T00:00:00Z`; configure `WORLD_DAY_LENGTH` and `WORLD_EPOCH` consistently across gateways. Clients receive time on join, every five seconds, and at dawn/day/dusk/night transitions. Restarting preserves world time with identical configuration; positions and memberships reset.

Connections have bounded queues, strict input validation, access-token expiry, and graceful shutdown. Character membership ends on leave/disconnect; zero input stops movement, and stale directions expire after 250 ms. Realtime integration tests use the Docker-free harness and exercise authenticated ownership, movement, duplicate membership, clock cadence/events, leave/rejoin, invalid frames, expiry, and shutdown.

### Development world viewer

Open [http://localhost:8080/debug/world](http://localhost:8080/debug/world), or follow **View live world** on the launcher. The page shows every zone as a top-down canvas with labelled moving player/bot dots, the total player count, and a sky bar driven by the server clock. It uses a read-only feed polled twice a second and needs no login or external assets. Both debug routes exist only when `APP_ENV=development`; they return 404 in production. The viewer does not join a zone or count as a player.

For a quick 20-bot demo, run these commands in separate terminals from the repository root:

```sh
GOCACHE=$PWD/.gocache AUTH_RATE_LIMIT=1000 WORLD_DAY_LENGTH=20s make dev
GOCACHE=$PWD/.gocache BOT_COUNT=20 BOT_DURATION=60s make bots
```

Set `BOT_COUNT=N` to choose the load. Registration and login consume at least `2*N` authentication requests from the shared IP allowance; raise `AUTH_RATE_LIMIT` on the development gateway accordingly. `WORLD_DAY_LENGTH=20s` makes a full day/night cycle visible quickly. Keep the gateway running while bots run; dots disappear when bots disconnect.

On a stronger server, raise a zone's `snapshot_hz` in `content/world.json` from 5 to 10 or 20 (valid values are 1, 2, 4, 5, 10, 20), then restart the gateway. A separate content file can be selected with `WORLD_CONTENT_PATH`. Movement remains at 20 Hz. Measure cadence on the target machine with gateway and bots running alone before choosing a higher rate; the two-core Celeron N4020 hosts gateway, bots, PostgreSQL, and Redis together and cannot be assumed to sustain the declared rate under 100-player load.

### Bot load test

Start a local gateway with enough authentication allowance to provision 100 fresh accounts. Use an accelerated clock to observe all phase events during a one-minute run:

```sh
AUTH_RATE_LIMIT=1000 WORLD_DAY_LENGTH=20s make dev
# In a second terminal:
BOT_COUNT=100 BOT_DURATION=60s make bots
```

The bot command registers accounts, logs in, creates characters, joins the configured zone, and sends deterministic wandering directions at 20 Hz. Workload duration begins after all bots have joined; early connections keep receiving during provisioning. It checks connection stability, increasing ticks, input acknowledgments, periodic time samples, and cross-client clock agreement within 2 ms, then prints a JSON report. Nonzero exit means a connection, acknowledgment, protocol, or clock failure. Snapshot cadence is a reported metric: below 75% of the declared rate prints a WARNING and does not fail a stable run. Bot accounts remain in the local database; each run uses a fresh prefix. Apply this workload only to a development gateway.

Settings are `BOT_URL` (default `http://localhost:8080`), `BOT_ZONE` (`hub`), `BOT_COUNT` (`100`), `BOT_DURATION` (`60s`, minimum `6s`), optional `BOT_PREFIX` (up to 16 ASCII letters/digits/underscores), optional `BOT_PASSWORD`, and `BOT_COMPRESSION` (`false`; enable when testing a limited network). Unset passwords are generated securely and never logged. Automated integration exercises 100 simultaneous bots for 12 seconds with the default 24-minute clock and persistent homes enabled. Roaming bots ignore home metadata and invitations. The isolated 60-second live acceptance results are in [`docs/phase2-load-test.md`](docs/phase2-load-test.md); recovery history and machine limitations are in [`docs/progress.md`](docs/progress.md) and [`docs/decisions.md`](docs/decisions.md).

## Wardrobe and skins (Phase 3)

The data-driven [`content/items.json`](content/items.json) catalog contains 30 cosmetics across six slots and five rarities. Five starter clothes are granted to each account on first wardrobe access. Other cosmetics declare mission, shop, or event unlock sources and can only be granted by trusted server code; those gameplay systems arrive in later phases.

Inventory, equipped outfits, and five numbered presets persist in PostgreSQL. Equipping validates ownership and derives the slot from the item. Full skins replace slot clothes; slot clothes remove a full skin. Presets snapshot the current server outfit and validate ownership again on load. Unchanged operations retain the appearance version. Wardrobe unit/integration tests run without Docker with `go test ./server/internal/wardrobe ./server/migrations`.

The gateway validates and seeds the catalog on startup; `ITEMS_CONTENT_PATH` selects a different JSON file. Apply migrations before starting an external-database deployment. The container includes the default catalog.

On the authenticated WebSocket, send `{"version":1,"type":"list_inventory"}` to inspect owned cosmetics. Use a house mirror or clothing-store area, then send `{"version":1,"type":"equip","item_id":"canvas_cap"}` or `{"version":1,"type":"unequip","slot":"head"}`. Save the current outfit with `{"version":1,"type":"save_preset","preset_id":1,"name":"Street clothes"}` and restore it with `{"version":1,"type":"load_preset","preset_id":1}`. Every success returns private `wardrobe` state. Nearby players receive full appearance on spawn/change and retain it during position-only updates. The complete contract is in [`docs/protocol.md`](docs/protocol.md). Phase 4 restricts appearance changes to house mirrors and clothing-store areas.

## Repository map

```text
server/cmd/          runnable gateway and bot commands
server/internal/     backend domain and transport packages
server/migrations/   ordered PostgreSQL migrations
client/              Godot 4 client (Phase 9)
content/             data-driven items, houses, and missions
deploy/              production deployment assets
docs/                protocol, decisions, roadmap, and progress
```

## Houses (Phase 4)

Each player has one persistent private home, provisioned from the starter JSON layout in `content/houses/`. Interior geometry, doors, mirrors, movement bounds, and asset keys are data-driven. House persistence and content checks run without Docker: `go test ./server/internal/houses ./server/migrations`. `HOUSES_CONTENT_DIR` selects a different layout directory; the container includes the defaults.

Join `hub` and read the private `house` message with `action: home`. At the shared apartment door at `(0,0)` within radius 2, send `{"version":1,"type":"enter_house","home_id":"<your home ID>"}`. The server transfers the same socket into a private interior and sends a new snapshot and clock. The starter mirror at `(1,0)` has radius 2; equip/unequip/load-preset are allowed there. Send `{"version":1,"type":"exit_house"}` near the interior exit at `(0,0)` to return to your saved door position. Nearby open-world players then see the current outfit. A clothing-store circle at hub `(12,0)`, radius 2, also permits changes. Listing inventory and saving the current outfit do not require a mirror.

Owners send `invite_house` with an online `target_id` (character ID); the target receives the home ID for entry. Invitations last five minutes and are consumed on entry. Eight visitors plus the owner may occupy a home. `kick_house` with a visiting `target_id` returns that guest outside. Owner leave/disconnect returns all guests; owner exit alone lets guests stay. Friends management arrives in Phase 8; explicit invitations grant access now. House ownership/outfits persist; invitations and interior occupancy reset after disconnect/restart.

The complete message/error contract is in [`docs/protocol.md`](docs/protocol.md). Unit tests cover private instance isolation, door/exit/mirror/store proximity, invitation expiry/capacity, kicks, reserved exit capacity, and disconnect cleanup; gateway integration exercises the real PostgreSQL/WebSocket wardrobe and house flow.

## Mission engine (Phase 5)

Mission graphs in `content/missions/*.json` declare player counts, level/time admission, roles, bounded private geometry, reach/interact objectives, rewards, and failure timers. The first solo mission, **First Delivery**, awards 100 XP, 25 coins, and `solar_halo`. Definitions are validated before startup; mission item drops must exist in the item catalog with a mission unlock source. Partner and group gameplay are described below.

Every run stores its definition in PostgreSQL. Successful settlement atomically updates character XP/coins and owned inventory, records a unique per-run receipt, and marks success. Concurrent retries cannot award twice. An unfinished run fails with `server_restart` after a gateway restart; already committed success and rewards remain durable. Persistence/content/migration checks run without Docker with `go test ./server/internal/missions ./server/migrations`.

The authenticated board is `GET /api/v1/missions`. Join a zone, send `mission_start` with `mission_id: first_delivery`, then `mission_ready`. Mission snapshots contain the objective graph, private server position, acknowledgment, and shared clock. Send ordinary direction `input` plus `mission_interact` with `step_id` at a parcel checkpoint. Reach the return checkpoint to finish. `mission_leave` releases the result; send `join_zone` to roam again. Reconnect automatically resumes the same run during its content grace period. Wardrobe mutations require returning to a house/store. See [`docs/protocol.md`](docs/protocol.md) for the contract.

`MISSIONS_CONTENT_DIR` selects the catalog directory and `MISSION_MAX_INSTANCES` bounds concurrent/retained instances (default 256). Each mission runs a cancellable 20 Hz goroutine, publishes at 5 Hz, and reclaims terminal state after its content cleanup timer. The container includes the default mission content.

Run the complete solo bot against a development gateway:

```sh
make dev
# In a second terminal (one bot; duration includes account provisioning):
BOT_MISSION=first_delivery BOT_DURATION=60s make bots
```

The mission bot queries the board, follows the server graph using direction and interaction inputs, reconnects after its first completed objective, verifies retained progress, finishes, retries three terminal commands, and cleans up. It prints the committed reward report and exits nonzero on failure. `TestSoloMissionBotRewardsExactlyOnce` runs that public flow with embedded PostgreSQL/Redis and asserts one receipt, exactly 100 XP/25 coins, one cosmetic, and no leaked memberships. Service tests independently race twelve settlement attempts and verify atomic rollback.

## Night Delivery (Phase 6)

`content/missions/night_delivery.json` defines a night-only two-player delivery with driver/infiltrator roles, live distraction support, a joint parcel handoff, and a security trap requiring a nearby revive. Each human earns 200 XP, 60 coins, and `solar_halo`; staying within six units for at least 80% of running ticks earns another 50 XP and 10 coins. Both human receipts and rewards commit atomically. NPC partners receive no persistent rewards. Send `mission_queue` with `mission_id: night_delivery` to auto-match, or `mission_invite` with a known friend's character `target_id`; the recipient sees the invitation on their authenticated mission board and accepts with `mission_accept` naming the inviter's character. Both humans send `mission_ready`. After 30 seconds alone, the server supplies a simple AI infiltrator. Invitations use known character IDs until the Phase 8 friendship graph is implemented. Downed teammates need `mission_revive` within 1.5 units before the shared 15-second deadline; `mission_ping` shares your server position for five seconds. The protocol documents authority, reconnect, and cleanup. Pairing and bot acceptance are tracked in `docs/progress.md`.

Run the public acceptance bot against a gateway during night:

```sh
BOT_MISSION=night_delivery BOT_PARTNER=queue BOT_DURATION=60s make bots
BOT_MISSION=night_delivery BOT_PARTNER=invite BOT_DURATION=60s make bots
BOT_MISSION=night_delivery BOT_PARTNER=npc BOT_DURATION=60s make bots
```

Queue/invite modes provision two humans; NPC mode provisions one and waits the full 30 seconds. The bot follows role objectives, reconnects with the same team, shares pings, revives the trapped infiltrator, observes committed success on every human socket, and then releases the team. `TestNightDeliveryBotsAndNPCFallback` exercises all three modes with embedded PostgreSQL/Redis and verifies exact rewards, one receipt/cosmetic per human, no durable NPC run, and cleared public/private memberships.

## Operation Blackout (Phase 7)

`content/missions/operation_blackout.json` defines a night-only operation for 8–20 players, with squads of four assigned Hacker, Medic, Scout, and Breacher roles. Its 15-minute graph requires four simultaneous district holds, role contributions to vault security/breach/escape preparation, and extraction by every participant. The final squad may have fewer than four members. Difficulty scales through longer power holds, more occupants per district, and more distinct contributors per vault task.

Group persistence stores the frozen roster size and contribution scores. Each player earns 500 XP, 150 coins, and `solar_halo`, plus one XP/coin per contribution point capped at 200. Completed simultaneous hold ticks award one point each; a unique role task or extraction awards 100. All player receipts, rewards, and scores commit together, and retries cannot duplicate or change rewards. Docker-free content/persistence checks run with `go test -p 1 ./server/internal/missions ./server/migrations`. Join a zone and send `mission_group_create` with `mission_id: operation_blackout` and `player_count: 8..20`. Other players join with `mission_group_join` and the returned `run_id`; everyone sends `mission_ready`. Use ordinary direction inputs and role interactions. Snapshots expose squad, contribution, the shared stage/difficulty, and compact recipient-specific objective progress; clients resolve objective geometry and roles from the board definition. Reconnect resumes the same slot; abandonment or elapsed grace fails the group. See [`docs/protocol.md`](docs/protocol.md).

Run the public bot acceptance during server night:

```sh
BOT_MISSION=operation_blackout BOT_GROUP=true BOT_COUNT=20 BOT_COMPRESSION=true BOT_DURATION=120s make bots
```

The bot waits for join acknowledgments, uses a 20 Hz input timer with at most four unacknowledged directions, divides the roster among districts, performs each owned role task, and extracts every player before releasing the group. After every player observes committed success, it drains pending command rejections and requires cleanup on every socket. It fails on disconnects, missing acknowledgments/stages/rewards, measured simulation below 19 Hz, or simulation work exceeding a 50 ms tick budget. The isolated 20-player, two-CPU acceptance measured 19.99997 Hz with no disconnects and 20 durable receipts. Results, limits, and reproduction are in [`docs/phase7-load-test.md`](docs/phase7-load-test.md). `TestOperationBlackoutBots` also covers eight players and a nine-player partial final squad. Progress is tracked in `docs/progress.md`.

## Godot client (Phase 9)

Import `client/project.godot` in Godot 4.3 or newer and run the main scene. Start the gateway with `make dev`, then register/log in and create your character. The native desktop client supplies bearer headers to HTTP and WebSocket requests; tokens stay in memory. Set `PROJECT_MISSION_URL` or edit the address on the login screen. Godot browser exports still need adaptation to the browser handshake used by `/play`.

Use WASD to roam and Space to jump, hold the right mouse button to orbit, and scroll to zoom. The hub uses placeholder primitives and authoritative content bounds. Validate the client with `python3 client/tools/check.py`; set `GODOT` if the engine is not on PATH. `python3 client/tools/live_check.py` builds and owns a development gateway, tests two native clients, and shuts down its dependencies. It needs free ports 18089, 5432, and 6379. After editing server content, run `python3 client/tools/sync_content.py`.

The sun, procedural sky, ambient light, and emissive windows follow the gateway's shared clock. Try `WORLD_DAY_LENGTH=20s make dev` for an accelerated visual cycle. Clients interpolate server observations with monotonic elapsed time between updates.

Press H at your home door to enter, then E near the mirror to open the wardrobe. Select an owned item for a live 3D preview, equip/unequip it, or save/load one of five presets. H exits near the interior door. Other nearby players see the confirmed outfit. Asset replacement paths and the modular rig are documented in [`client/ASSETS.md`](client/ASSETS.md).

M opens the authenticated mission board: start a solo mission, queue/invite a partner, or create/join a group using its run ID. Press Ready in the mission HUD, follow the displayed checkpoints, use E to interact, R to revive, and P to ping. Reach objectives complete on the server. The HUD shows objectives, timer, partners, squad progress, and committed rewards; Leave mission returns to town.

F opens friends and parties. Copy your social ID for friendships, party invites, and whispers; copy your character ID for house visits and partner invitations. Parties support four members. Enter focuses chat; choose zone, party, family, or whisper and send plain text. Home / visits lists invitations and owner controls. Esc closes panels/releases typing focus; Log out ends the session.

For GDScript lint, install `gdtoolkit==4.3.3` and run `python3 client/tools/lint.py`. Its parser cache stays in `.devdata` on restricted machines.

Client checks are available as `make client-test`, `make client-live-test`, and `make client-lint`. CI pins Godot 4.3 and gdtoolkit 4.3.3, with a virtual display for graphical and two-process acceptance. The completed checks, reproduction commands, limitations, and manual two-window checklist are in [`docs/phase9-client-test.md`](docs/phase9-client-test.md).

## Outrider operator and practice range

The existing town now supports an original skinned tactical operator, blended
movement/action clips, normalized walk/run/sprint/crouch, independent touch actions,
first/third-person cameras and a server-owned practice range. On PC hold **Shift**
to sprint, **Ctrl** to crouch, left/right mouse to fire/aim, **R** to reload and
**1–4** to select rifle/pistol/shotgun/sniper. **C** switches camera; use **Capture
mouse** for continuous mouse look. Existing homes, outfits, friends and missions
remain available. Browser **Settings** saves FOV, sensitivity, inversion, touch
size/placement, graphics and frame caps. See the [implementation and remaining
limitations](docs/shooter-upgrade.md), including actual validation and performance
limits. This is an original stylized upgrade; combat currently targets practice
silhouettes and awards no persistent rewards.

The [tactical movement upgrade](docs/tactical-movement.md) adds shared Go-owned
acceleration, stamina, tactical sprint, directional dodge and sprint-to-slide,
with Godot/Three.js prediction and replicated animation states. Hold **Z** for
tactical sprint, **Q/G** to dodge left/right, **X** to evade in the held direction,
and **Ctrl** while sprinting to slide. The detailed roadmap and acceptance status
are in [PROGRESS.md](PROGRESS.md).

The native wardrobe now provides full-body 3D inspection, rotate/zoom and animation
previews while keeping server-backed equipment and outfits. Build with
`make native-build PLATFORM=Windows` or `PLATFORM=Android` after installing the
matching templates/tools. See the [verified upgrade report](docs/upgrade-report.md)
for acceptance evidence, downloads/build paths and remaining production work.

## Window vaulting and mantling

Space selects a nearby valid open-window vault or obstacle mantle before ordinary jumping. The touch Jump button changes to Vault/Mantle. Both clients send the same `traverse` target request; Go owns admission and every movement step. The cafe's northwest rear window is open for traversal. A low crate at (-10, -10) and a raised platform at (8, -8) are mantle targets. Browser reproduction and current scoped checks are recorded in `docs/traversal-test.md`.

The licensed Warden operator is now the shared default in native gameplay, browser
play, and both wardrobe previews. It retains 122 bones, 29 clips and PBR textures
within a configured 18,000-triangle operator budget. See
[verified continuation and appearance limits](docs/upgrade-report.md#warden-continuation--2026-11-21)
and the attribution shipped beside each GLB. Warden's futuristic armor does not
match the contemporary cap-and-uniform reference.

Practice weapon content now covers assault rifle, SMG, sniper, marksman, shotgun,
LMG and pistol. The authoritative gunsmith validates compatible optics/muzzle/
grip parts and saves five named private builds in PostgreSQL (migration 9). See
[protocol additions](docs/protocol.md#version-1-additive-practice-gunsmith-messages-2026-11-21).

Use **Gunsmith** in the native/browser town toolbar to inspect and equip a build,
or save/load one of five private slots. Keys **1–7** switch the seven practice
weapons. Hold aim to use the equipped optic's magnification. Native and browser
show the same compatible parts; the native Warden rig also carries third-person
weapons. Production art/device limits and actual captures are recorded in
[the upgrade report](docs/upgrade-report.md#client-gunsmith-and-weapon-handling-acceptance--2026-11-21).
For an existing external development database, run `go run ./server/cmd/migrate`
before restarting the rebuilt gateway. The embedded-dependency development mode
applies pending migrations automatically. Existing exported executables/APKs
predate this continuation and need a fresh export.

Airborne ledge grips and shooter continuation are documented in
[`docs/upgrade-report.md`](docs/upgrade-report.md). Hold Space while jumping toward
an authored climbable object; press Space again while hanging to climb, or crouch
to drop. The server validates the grip and landing, and shared content supplies
weapon power, material penetration and the opt-in live-fire arena. Existing town,
wardrobe, missions and saved gunsmith builds remain available.

The shooter continuation now includes thirteen original compact GLB firearms,
finite server ammunition, compatible additional gunsmith slots and 2x/3x/6x optics,
opt-in PvP, penetration and synchronized breakable windows. F8 enters live fire,
F9 returns to town, F10 changes a supported fire mode; visible buttons and native
touch buttons perform the same server commands. Look up, hold Space while jumping
at a reachable ledge, release and press again to climb; crouch drops. Looking toward
a suitable broken window keeps contextual vaulting. See the dated acceptance and
unfinished production gates in [`docs/upgrade-report.md`](docs/upgrade-report.md).

### Handling and damage feedback (2026-11-23)

Hold Shift with WASD to sprint. On touch, tap Sprint or Tactical once, then use
the thumbstick; tap again to cancel. Firing lowers sprint to a moving run; aiming
keeps movement at the authored aim speed. Both clients show accepted damage at
the crosshair and incoming damage on screen. Enter the combat range with F8 or
the visible button to damage other active combatants; town players stay protected.

Focused live checks: `node server/internal/launcher/web/play/tests/handling-smoke.mjs`
and native `handling_live.gd` / `combat_live.gd` through `client/tools/check.py`.

Shotguns now emit eight authoritative pellet rays per cartridge. The authored
cartridge damage is divided among the rays; one trigger consumes one round.
Damage readouts sum actual target/player contacts and solid cover still blocks
the shot. Rifle behavior retains its existing single-ray contract.

### Gun effects (2026-12-20)

Firing shows a muzzle flash and drifting smoke at the weapon's real muzzle
socket and ejects tumbling shell casings from the ejection port, with a short
muzzle light. Effects follow the visible weapon (first-person viewmodel or
third-person rig) and also play for other players' shots. Everything is pooled
and bounded for mobile (8 flashes, 3 lights, 20 smoke puffs, 16 casings) with
no allocation per shot, and is spawned only from server-accepted shots, so
there is no protocol change.

Focused checks: `node --test server/internal/launcher/web/play/tests/gun-effects.test.mjs`
and native `tests/gun_effects_test.gd` through `client/tools/check.py`.

### Weapon handling feel (2026-12-22)

Each weapon class now has data-authored handling in `content/world.json`:
base/moving/airborne spread, aim spread multiplier, switch delay and recoil
recovery. The Go server validates the profiles, enforces each weapon's switch
delay in `ready_ms`, and computes spread from authoritative movement, aim and
airborne state. Both clients mirror the spread math and use `ready_ms` for a
viewmodel switch dip and each weapon's recovery window for camera/viewmodel
recoil. No protocol message changed.

Focused checks: `go test ./server/internal/combat ./server/internal/world`,
`node --test server/internal/launcher/web/play/tests/weapon-handling.test.mjs`,
and native `tests/weapon_handling_test.gd` through `client/tools/check.py`.

### Health and shooting direction

Both clients show authoritative HP, recent `-HP` loss, a trailing damage bar and a
low-health warning. Live-fire deaths show the server respawn countdown; combat
mission deaths show mission failure. Respawn and leaving combat clear old damage
feedback. The bar uses the server's maximum health.

Hold Aim or Fire to turn the entire player toward the camera's shooting angle.
Strafing keeps that direction through a full 360-degree turn, and accepted shots
replicate the same facing to other players. First-person turning follows the view;
climbing and hanging keep their server-defined contact direction.

Focused checks: `node --test server/internal/launcher/web/play/tests/combat-feedback.test.mjs`
and native `health_feedback_test.gd` / graphical `shooting_angle_render.gd`.


### Current artwork and combat

Both clients now use thirteen licensed artist firearm models and the Ranger human
operator with fitted tactical equipment and textured fabric. Original operators
remain available; source/credits are in `content/weapon_art.json` and asset licence
files. Foot support follows collision surfaces without changing server movement.

Choose **Urban Patrol** from Missions, ready up, defeat three guards, then return
to extraction for 80 XP / 45 coins. Damage, ammo, enemy movement, deaths and rewards
are server-owned. Hold Shift to sprint, or tap the touch Sprint button; movement
continues while firing. R reloads in combat missions. Shotguns fire eight pellets
per cartridge and accepted damage is displayed by the crosshair.

Weapon replacements enter through `tools/assets/import_weapon.py <source folder>`:
provide a GLB/glTF/OBJ/static FBX, `sockets.json`, and a `LICENSE.txt` with source,
author and license. The importer normalizes to metres (Y up, -Z muzzle, origin at
`right_grip`), merges materials, writes LOD0 12k-18k / LOD1 mid / LOD2 <=3k GLBs to
both client asset trees, validates sockets/budgets/scale/orientation, updates the
registry, and renders `docs/weapons/<asset>-turntable.png`. Candidates stay behind
the shipped fallback until imported with `--approve` after visual review.
`docs/asset-licenses.md` lists every model and its license. The current AR-4
candidate is an unapproved synthetic pipeline test fixture; its three LODs total
15,120 / 7,498 / 2,813 triangles with one shared PBR texture. Imported assets use
LOD0 in first person, previews and menus and LOD2 on third-person avatars.

Open `http://127.0.0.1:8080/play` and refresh for current assets, or run the Godot
client. Native package locations and device limitations are in
[docs/client-exports.md](docs/client-exports.md); current evidence and remaining
production work are in [docs/upgrade-report.md](docs/upgrade-report.md).

Native startup preloads the operator before opening the live socket, and chat
leaves the health HUD clear. Death discards unacknowledged movement while keeping
input sequences monotonic. In-flight movement rejected after death does not leave
a gameplay error banner. Connected acceptance: browser `tests/health-smoke.mjs`
and native `tests/health_combat_live.gd`; both use the existing gateway.

Movement and weapon controls now sample at roughly 60 Hz in both clients;
movement messages retain the server's 20 Hz cadence. Local rendering fills the
gaps with collision-checked visual motion and the camera follows horizontal
movement immediately. Native sky lighting updates at 4 Hz, and browser rendering
adapts its resolution under load at every quality level. The native client scales
its 3D viewport separately from the HUD on slower renderers. Medium uses native pixel
resolution. Shift/touch sprint, aiming, firing and release are checked together
by browser `tests/handling-smoke.mjs` and native `tests/handling_live.gd`.

Initial browser entry now prepares the player/weapon textures and shaders before
enabling controls. Later streaming stays independent of movement. HUD updates
avoid repeated layout work, and weapon/foot IK reuses each actor's bone handles.
Low can adapt the 3D image down to half resolution under sustained load; HUD and
touch coordinates keep their normal resolution. Native adaptation prioritizes
the 30 FPS gameplay floor and retains full detail above it.

GPU performance acceptance is reproducible with
`BROWSER_TEST_GPU=1 BROWSER_HEADFUL=1 PERFORMANCE_MIN_FPS=28 node server/internal/launcher/web/play/tests/performance-smoke.mjs`
and native `tests/performance_live.gd` through `client/tools/check.py`'s graphical
`run` helper, with `NATIVE_REQUIRE_GPU=1 PERFORMANCE_MIN_FPS=28`. The gateway must
be running. Reports identify the real GPU and measure run/sprint/fire/aim while
checking accepted movement, shooting and reloads. `PERFORMANCE_PROFILE=1` adds a
browser CPU profile for diagnosis; leave it off for normal FPS measurement.
