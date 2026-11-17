# Project Mission protocol

Protocol version: **1**

This document is the source of truth for all public HTTP and WebSocket messages. Breaking changes increment the protocol version; additive fields remain backwards compatible.

## HTTP conventions

- JSON is UTF-8 and uses `snake_case` field names.
- Successful JSON endpoints return `Content-Type: application/json`.
- Errors use `{ "error": { "code": "machine_code", "message": "human readable" } }` for the account API.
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

## Accounts (Phase 1)

All account routes are under `/api/v1`. Send `Content-Type: application/json` on POST requests. Bodies are limited to 8192 bytes; unknown fields and trailing JSON values are rejected. Account responses have `Cache-Control: no-store`. Tokens belong in request bodies or authorization headers, never URLs.

### `POST /api/v1/auth/register`

Request:

```json
{"email":"player@example.com","password":"correct horse battery"}
```

Returns HTTP 201:

```json
{"id":"9d4b2f14-026b-4652-8131-fca590fdc632","email":"player@example.com"}
```

Email is trimmed, lowercased, limited to 254 bytes, and validated as an ASCII email address without a display name. Passwords contain 12–128 bytes and are never trimmed. Duplicate normalized emails return HTTP 409. Registration creates the account; login obtains tokens.

### `POST /api/v1/auth/login`

Accepts the same fields as registration. Wrong passwords and nonexistent accounts both return HTTP 401 with the same error. Successful login returns HTTP 200:

```json
{
  "access_token":"<access JWT>",
  "refresh_token":"<refresh JWT>",
  "token_type":"Bearer",
  "expires_in":900
}
```

`expires_in` is the access token lifetime in seconds. Defaults are 15 minutes for access and 30 days for refresh, configurable by the operator. JWTs use HS256, issuer `project-mission`, audience `project-mission-client`, UUID subject/account and token ID claims, `iat`, `nbf`, `exp`, and `token_use` (`access` or `refresh`). Refresh tokens also contain `family_id`. The server validates token purpose as well as signature and claims.

### `POST /api/v1/auth/refresh`

Request:

```json
{"refresh_token":"<refresh JWT>"}
```

Returns HTTP 200 with a new token pair in the login response format. Refresh is single use: the server atomically revokes the submitted token and stores the replacement. Replaying a rotated or revoked token returns HTTP 401 and revokes every refresh token in that session family, including any replacement obtained concurrently. Clients must serialize refresh requests and replace both stored tokens after success; after an uncertain refresh result, log in again. Separate logins have independent session families.

### `POST /api/v1/auth/logout`

Accepts the same request as refresh. Returns HTTP 204 with no body after revoking the entire session family. A previously rotated or revoked token can still log out its family while its JWT remains unexpired; repeated logout is idempotent. Invalid or expired JWTs return HTTP 401. Clients should discard both tokens. Access tokens already issued remain valid until their short expiry.

### `POST /api/v1/characters`

Requires `Authorization: Bearer <access JWT>`. Request:

```json
{"name":"NightRunner"}
```

Returns HTTP 201:

```json
{"id":"63e037cd-916d-411c-96af-c599f21c8099","name":"NightRunner","level":1,"xp":0,"coins":0}
```

Each player owns one character. Names contain 3–24 ASCII letters, digits, underscores, or hyphens and are globally unique ignoring case. Only `name` is accepted: account ownership comes from the validated access token, and progression comes from database defaults. A second character or conflicting name returns HTTP 409.

### `GET /api/v1/characters`

Requires `Authorization: Bearer <access JWT>`. Returns HTTP 200 with only the authenticated account's character:

```json
{"characters":[{"id":"63e037cd-916d-411c-96af-c599f21c8099","name":"NightRunner","level":1,"xp":0,"coins":0}]}
```

Before creation, the response is `{"characters":[]}`. Refresh JWTs cannot authorize character requests.

### Account errors and rate limits

Errors have the shape:

```json
{"error":{"code":"invalid_input","message":"Invalid request fields."}}
```

| HTTP status | Code | Meaning |
| --- | --- | --- |
| 400 | `invalid_input` | Invalid fields, JSON, or connection address. |
| 401 | `unauthorized` | Missing/invalid access token, bad credentials, expired refresh token, or replay. |
| 409 | `conflict` | Duplicate email, character, or character name. |
| 413 | `body_too_large` | Request exceeds 8192 bytes. |
| 415 | `unsupported_media_type` | POST requires JSON. |
| 429 | `rate_limited` | Shared authentication request allowance exhausted. |
| 503 | `service_unavailable` | Dependency unavailable or bounded password workers busy. |

All four authentication routes share a Redis-backed limit per direct connection IP, default 10 requests in a one-minute window starting with the first request. Invalid requests count too. `Forwarded` and `X-Forwarded-For` are ignored; behind a proxy, clients share the proxy's allowance. HTTP 429 and 503 include `Retry-After` in seconds. Redis failures fail closed with HTTP 503. Character routes require authentication but do not consume this auth allowance.

## Realtime world (Phase 2)

`GET /api/v1/ws` upgrades to WebSocket using `Authorization: Bearer <access JWT>`. Refresh tokens and tokens in URLs are rejected. The account must already own a character; its identity comes from the database. Browser clients will need an authenticated header-capable transport; a browser authentication handshake is outside this phase. Origin-bearing requests must match the gateway origin. Connections close at access-token expiry; reconnect with a refreshed access token.

All frames are UTF-8 JSON text with `version: 1` and `type`. Send only the fields shown below. Unknown fields, invalid types, trailing JSON, and unsupported versions are rejected. Movement uses horizontal `x`/`z`; entity IDs are character IDs. No client position, speed, identity, progression, or reward is accepted.

```json
{"version":1,"type":"join_zone","zone_id":"hub"}
{"version":1,"type":"input","move":{"x":1,"z":0},"seq":1}
{"version":1,"type":"leave"}
```

A socket joins one zone at a time. A character can have only one active membership across sockets/zones. `leave` acknowledges with `left` and allows rejoining; disconnect removes membership. Each join starts at the content-defined spawn with sequence zero. Input sequences are positive uint64 values strictly increasing within that membership. Components must be finite numbers in [-1,1]; diagonal directions are normalized. Send input at 20 Hz, including zero to stop. An input expires after 250 ms without a replacement.

On join the server sends an interest-filtered `snapshot`, then `world_time`:

```json
{"version":1,"type":"snapshot","zone_id":"hub","self_id":"<owned character ID>","snapshot_hz":5,"tick":42,"last_seq":0,"entities":[{"id":"<character ID>","name":"NightRunner","position":{"x":0,"z":0}}]}
{"version":1,"type":"world_time","tick":42,"last_seq":0,"time":{"day":320,"fraction":0.25,"hour":6,"phase":"dawn","server_unix_ms":1794873600000,"day_length_ms":1440000}}
```

Every 50 ms (20 Hz) the server advances positions by at most content-defined speed × 0.05 seconds and clamps to zone bounds. Interest queries and `delta` messages run at the zone's declared `snapshot_hz` (default 5 Hz, one update every 200 ms). The value must be a positive divisor of 20 and is included in the initial snapshot. Inputs and simulation remain at 20 Hz. Extra inputs never increase movement speed; delayed ticks do not catch up movement. Tick numbers increase globally within a gateway process and reset on restart. `last_seq` acknowledges the most recent applied direction. The spatial grid includes only entities within the receiver's content-defined interest radius, including self. An entity entering interest appears in `added`, a changed visible entity in `updated`, and an entity leaving interest or disconnecting in `removed`. Apply those lists to the snapshot. Empty lists may be omitted; even an empty delta confirms snapshot cadence. Tick numbers can therefore advance by multiple simulation steps between deltas.

```json
{"version":1,"type":"delta","zone_id":"hub","tick":43,"last_seq":1,"updated":[{"id":"<character ID>","name":"NightRunner","position":{"x":0.3,"z":0}}],"removed":["<departed character ID>"]}
{"version":1,"type":"left","tick":0,"last_seq":0}
```

World time is derived from `WORLD_EPOCH` (UTC RFC3339, default `2026-01-01T00:00:00Z`) and `WORLD_DAY_LENGTH` (default `24m`, minimum `20s`, whole milliseconds), consistently across zones and gateway restarts with identical configuration. `day` is the signed day index since the epoch, `fraction` is [0,1), and `hour` is fraction × 24. `server_unix_ms` timestamps the observation. Interpolate elapsed real time divided by `day_length_ms` between observations. The server broadcasts `world_time` every five seconds and `time_event` when crossing `dawn`, `day`, `dusk`, or `night` thresholds from `content/world.json`. Dawn is 06:00–07:00, day 07:00–18:00, dusk 18:00–19:00, night 19:00–06:00. Each crossed boundary emits once; after a long process suspension, event replay is bounded to the current and preceding day. Event names identify the crossed boundary; the attached time describes the current observation.

```json
{"version":1,"type":"time_event","tick":200,"last_seq":0,"event":"night","time":{"day":320,"fraction":0.8,"hour":19.2,"phase":"night","server_unix_ms":1794873600000,"day_length_ms":1440000}}
{"version":1,"type":"error","tick":0,"last_seq":0,"error":{"code":"invalid_input","message":"Invalid realtime message."}}
```

The gateway supports negotiated `permessage-deflate` compression with context takeover. Bot loads use uncompressed frames by default to conserve CPU on the development machine. Limits apply to decoded input frames.

Transport limits: 4096-byte text frames, 60 messages per second with a bounded burst of 120 frames per connection, five seconds to join after connecting/leaving, two-second write deadlines, and a 64-message bounded output queue. Slow readers are disconnected and removed from the world. Socket errors use the account error shape inside a versioned `type: error` frame. Codes are `invalid_input`, `not_joined`, `already_joined`, `unknown_zone`, `zone_full`, and `invalid_sequence`; `rate_limited` ends the connection. Invalid frame format ends the connection with 1008 (1003 for binary frames, 1009 for oversized frames); expired JWTs use 1008, slow readers use 1013, and shutdown uses 1001. Pre-upgrade failures use HTTP 401 (JWT), 409 (`character_required`), or 503 (database/world unavailable). No in-memory world positions persist across gateway restarts.

## Development world inspection (Phase 2)

These read-only routes are registered only when `APP_ENV=development`. In production and all other environments both return HTTP 404. They require no account token, expose only public character state, and never join or change the world. Responses use `Cache-Control: no-store`.

### `GET /debug/world`

Returns HTTP 200 with a self-contained HTML canvas viewer. The viewer polls the state endpoint twice a second with one request at a time, displays every zone's labelled characters and the total player count, and interpolates the sky bar from the server's clock. The launcher links here in development.

### `GET /debug/world/state`

Returns HTTP 200 with a simulation-owned copy of all zones and members (including characters outside another player's interest radius):

```json
{
  "version": 1,
  "tick": 120,
  "time": {"day": 0, "fraction": 0.5, "hour": 12, "phase": "day", "server_unix_ms": 1763395200000, "day_length_ms": 20000},
  "player_count": 1,
  "zones": [{
    "id": "hub",
    "bounds": {"min": {"x": -500, "z": -500}, "max": {"x": 500, "z": 500}},
    "snapshot_hz": 5,
    "entities": [{"id": "<character UUID>", "name": "NightRunner", "position": {"x": 0.3, "z": 0}}]
  }]
}
```

Empty zones have `"entities":[]`; `player_count` counts memberships across all zones, excluding observers. Clock fields have the same meaning as WebSocket world time. A stopped or unavailable world returns HTTP 503 with `{"error":{"code":"world_unavailable","message":"World inspection temporarily unavailable."}}`. POST and other write methods return HTTP 405; no debug write endpoint exists.
