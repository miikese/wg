# Project Mission

Project Mission is a server-authoritative, open-world multiplayer mission game with a Go backend and a Godot 4 client. Development follows the phase plan in [`docs/phases.md`](docs/phases.md); resumable status lives in [`docs/progress.md`](docs/progress.md).

## Prerequisites

- Go 1.22+
- Optional: Docker with the Compose plugin
- Optional: `golangci-lint`

## Start locally without Docker

The default development command starts embedded PostgreSQL 16 and Redis, then runs the gateway:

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
