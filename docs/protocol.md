# Project Mission protocol

Protocol version: **1**

This document is the source of truth for all public HTTP and WebSocket messages. Breaking changes increment the protocol version; additive fields remain backwards compatible.

## HTTP conventions

- JSON is UTF-8 and uses `snake_case` field names.
- Successful JSON endpoints return `Content-Type: application/json`.
- Errors use `{ "error": { "code": "machine_code", "message": "human readable" } }` once the public API is introduced in Phase 1.
- Clients must ignore unknown response fields.

## Operational endpoints

### `GET /healthz`

Liveness probe. Returns HTTP 200 with `{ "status": "ok" }` whenever the process is serving HTTP.

### `GET /readyz`

Readiness probe. Returns HTTP 200 with dependency states when PostgreSQL and Redis are reachable, otherwise HTTP 503.

```json
{
  "status": "ready",
  "checks": {
    "postgres": "ok",
    "redis": "ok"
  }
}
```

### `GET /api/status`

Runtime information used by the embedded launcher. The endpoint always returns HTTP 200 while the gateway can serve requests. `status` is `ready` when all dependencies are reachable and `degraded` otherwise. Dependency values are `ok` or `unavailable`.

```json
{
  "status": "ready",
  "version": "dev",
  "uptime_seconds": 42,
  "env": "development",
  "dependencies": {
    "postgres": "ok",
    "redis": "ok"
  }
}
```
