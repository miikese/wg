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
