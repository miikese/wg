# Architecture decisions

## ADR-001: One Go module at the repository root

**Status:** accepted — 2026-11-17

The server commands and internal packages share one root Go module. This keeps CI, tooling, and future content validation simple while preserving the required `server/` layout. The provisional module path is `github.com/project-mission/project-mission`; it can be changed once the permanent repository URL is known.

## ADR-002: Liveness is independent from dependency readiness

**Status:** accepted — 2026-11-17

The gateway starts even if PostgreSQL or Redis is temporarily unavailable. `/healthz` reports that the process is alive, while `/readyz` returns 503 until both dependencies respond. Container orchestration can therefore restart crashed processes without creating restart loops during dependency recovery.

## ADR-003: Local development and tests are Docker-independent

**Status:** accepted — 2026-11-17

This development machine has no sudo or Docker access, so Phase 0 development and tests must not rely on containers. `docker-compose.yml` remains available for environments that support it, while `make up` detects when Docker Compose is unavailable and prints `docker compose not available, use: make dev` instead of crashing.

`make dev` enables embedded dependencies only when both `DEV_EMBEDDED_DEPS=true` and `APP_ENV=development`. It starts a real PostgreSQL server through `github.com/fergusstrange/embedded-postgres`, storing its files beneath the gitignored `.devdata/` directory and listening on port 5432 with `mission` as the user, password, and database. It also starts `github.com/alicebob/miniredis/v2` on port 6379. Any other environment or flag combination uses the configured external dependency addresses and never starts embedded services implicitly.

Tests share a harness in `server/internal/testutil` that provides embedded PostgreSQL and Redis. This keeps integration behavior realistic without requiring Docker and prevents each package from inventing its own dependency lifecycle.

## ADR-004: The gateway exposes an embedded launcher and runtime status

**Status:** accepted — 2026-11-17

The gateway serves a responsive dark game-launcher page from `GET /`. Its HTML, CSS, and JavaScript are compiled into the binary with `go:embed`; it uses no external CDNs or fonts. The page identifies the game as `Project Mission`, uses cards and a subtle accent glow, and polls `GET /api/status` every two seconds.

`GET /api/status` returns `status`, `version`, `uptime_seconds`, `env`, and dependency states for `postgres` and `redis`. The launcher presents those fields and uses green/red lights for the two dependencies. Automated tests cover both the page and status endpoint.

## ADR-005: Accounts, sessions, and character ownership

**Status:** accepted — 2026-11-17

Phase 1 identifies accounts by a normalized, case-insensitive email address. Passwords are never trimmed and are stored only as salted Argon2id hashes (19 MiB memory, two iterations, one lane). Passwords must contain 12–128 bytes. Each account owns one character with a globally case-insensitive unique name; the server supplies level 1, XP 0, and coins 0. Character requests accept only a name, and authenticated identity determines ownership.

Access and refresh tokens are HS256 JWTs with distinct token-use claims, a fixed issuer/audience, expiry, and random identifiers. Access tokens default to 15 minutes; refresh tokens default to 30 days. `JWT_SECRET` must provide at least 32 bytes outside development. Development may generate an ephemeral key when it is unset, keeping secrets out of version control; a restart then invalidates existing tokens.

PostgreSQL stores only SHA-256 digests of refresh tokens. Refresh rotates the token atomically under a row lock. Reusing a rotated token revokes its session family; logout revokes that family. Other login sessions remain independent. Existing access tokens expire naturally within their short lifetime after logout.

Redis applies a shared per-IP fixed-window limit across authentication endpoints (default 10 requests per minute), using an atomic script and expiry. The gateway uses the direct connection address and ignores untrusted forwarding headers. Dependency failures return a retryable service error instead of bypassing the limiter. A bounded password-work queue prevents concurrent Argon2id requests from exhausting memory.

## ADR-006: Embedded migrations support local development and tests

**Status:** accepted — 2026-11-17

Ordered SQL migrations are embedded in Go and executed with `golang-migrate`. `make dev` applies them after its embedded PostgreSQL starts; integration tests use the same runner and files. `make migrate` and `make migrate-down` run a native Go migration command against `DATABASE_URL`, so account development never needs Docker. Non-embedded deployments apply migrations explicitly before serving account traffic.

## ADR-007: Versioned account transport and serialized session revocation

**Status:** accepted — 2026-11-17

REST paths are versioned under `/api/v1`; registration returns account identity and login issues a session. Names use 3–24 ASCII letters, digits, underscores, or hyphens. Auth POST bodies are capped at 8192 bytes and reject unknown fields; character ownership/progression are never request fields. Refresh and logout acquire the player row lock before token rows, serializing mutations across generations so an old-token replay or logout cannot leave a concurrently created child token active. Clients must serialize refresh and reauthenticate if the response is lost. The per-IP limiter uses connection IP only, so deployments behind a proxy share its allowance until trusted-proxy support is explicitly implemented. No realtime or later-phase features are included.

## ADR-008: Authoritative realtime ownership and shared world time

**Status:** accepted — 2026-11-17

Phase 2 uses one cancellable 20 Hz simulation goroutine to own all zone memberships, positions, input sequences, and visibility sets. Inputs replace directions; movement advances a fixed 50 ms step and never catches up missed ticks. Directions expire after 250 ms. A spatial hash grid restricts snapshots/deltas to exact radius queries; bounded output queues remove slow consumers without blocking the simulation. World definitions, speed, bounds, spawn, capacity, interest radius, and time-of-day thresholds live in `content/world.json`.

JWT-authenticated WebSockets select the account's character from PostgreSQL before upgrading. One character has one active membership, and connections end when the access JWT expires. Header authentication avoids tokens in URLs; a browser-compatible authentication handshake belongs to a future client phase. The world clock derives from an environment-managed epoch and day length, keeping zones and restarts consistent without mutable global clock state. Phase events follow content thresholds and five-second observations support client interpolation. World positions remain ephemeral in Phase 2.

## ADR-009: Snapshot cadence is independent from movement simulation

**Status:** accepted — 2026-11-17

The world simulates movement and accepts directions at 20 Hz. Each content-defined zone declares `snapshot_hz`, a positive divisor of 20, with the hub using 5 Hz. Snapshots expose that cadence so clients and load tests can verify it. Interest queries and deltas run only on publication ticks; speed, bounds, input expiry, and the world clock still run on every simulation tick. Sorted initial snapshots and reused visibility maps reduce work. Negotiated WebSocket compression reduces dense-zone JSON traffic.

The development machine has two Intel Celeron N4020 cores. Dense-spawn 100-bot runs at 20 Hz publication repeatedly filled bounded output queues; those failed runs are not acceptance evidence. The optimized 100-player simulation benchmark measured about 12.6 ms per tick before splitting publication cadence. The publication rate is therefore explicit content configuration, rather than an implicit promise to publish all nearby entity positions on every simulation tick. Keep queue bounds and movement validation in place, and verify the declared cadence under the final load configuration.
