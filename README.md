# Project Mission

Project Mission is a server-authoritative, open-world multiplayer mission game with a Go backend and a Godot 4 client. Development follows the phase plan in [`docs/phases.md`](docs/phases.md); resumable status lives in [`docs/progress.md`](docs/progress.md).

## Prerequisites

- Go 1.22+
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
```

Configuration is environment-driven; see [`.env.example`](.env.example). The gateway handles SIGINT/SIGTERM and drains HTTP requests before closing PostgreSQL and Redis clients.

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

Settings are `BOT_URL` (default `http://localhost:8080`), `BOT_ZONE` (`hub`), `BOT_COUNT` (`100`), `BOT_DURATION` (`60s`, minimum `6s`), optional `BOT_PREFIX` (up to 16 ASCII letters/digits/underscores), optional `BOT_PASSWORD`, and `BOT_COMPRESSION` (`false`; enable when testing a limited network). Unset passwords are generated securely and never logged. Automated integration exercises 100 simultaneous bots for 12 seconds with the default 24-minute clock. The isolated 60-second live acceptance report and machine limitations are recorded in [`docs/progress.md`](docs/progress.md) and [`docs/decisions.md`](docs/decisions.md).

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
