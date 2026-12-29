# Project Mission protocol

Protocol version: **1**

This document is the source of truth for all public HTTP and WebSocket messages. Breaking changes increment the protocol version; additive fields remain backwards compatible.

## Social systems (Phase 8, additive version 1)

Social commands use the existing JWT-authenticated `GET /api/v1/ws` connection. Create a character and join a zone within the existing five-second join deadline. Social state belongs to the authenticated **player UUID**, distinct from the character UUID used by world/mission messages. `social.self_id` gives the player's shareable social ID. No request accepts an actor, sender, balance, inventory, reward, or authoritative position.

```json
{"version":1,"type":"social","social":{"action":"list"}}
```

The envelope must contain exactly `version`, `type`, and `social`. The nested object must contain exactly `action` and that action's fields below. Unknown/null/extra fields, invalid UUIDs, unknown actions/channels/ranks, and malformed JSON produce `invalid_input` and close the socket under the existing strict-frame policy. Valid requests denied by permissions return an `error` frame and keep the socket open. Every social command consumes the account-wide request budget; chat also consumes a separate chat budget. Redis failure fails admission closed. Limits/vocabulary live in `content/social.json`, selected by `SOCIAL_CONTENT_PATH`.

| Action | Required fields in addition to `action` | Behavior |
| --- | --- | --- |
| `list` | none | Read private relationships, preferences, memberships, and active incoming invites. |
| `friend_request` | `target_id` | Send a directed request to an existing character's player; duplicate or reversed pending requests conflict. |
| `friend_accept` | `target_id` | Accept a pending request from this player; only its recipient can accept. |
| `friend_remove` | `target_id` | Remove an accepted friendship or cancel/decline a pending request in either direction; idempotent. |
| `block`, `unblock` | `target_id` | Set/clear an owned block preference. Blocking removes the friendship and pending invites directly between these players. |
| `mute`, `unmute` | `target_id` | Set/clear an owned incoming-chat suppression preference independently of blocking. |
| `report` | `target_id`, `reason` | Persist a private moderation report; reason is 1–1000 Unicode characters. Reports do not automatically penalize a player. |
| `party_create` | none | Create a party with the actor as leader; only one party per player. |
| `party_invite` | `target_id` | Leader invites an ungrouped player, subject to blocks and capacity. |
| `party_accept`, `party_decline` | `group_id` | Accept/decline the actor's incoming invitation to this party. Acceptance rechecks inviter leadership, blocks, expiry, and the four-member cap. |
| `party_kick` | `target_id` | Leader removes another member. |
| `party_leave` | none | Leave; leader transfers to the oldest remaining member (UUID breaks ties), or deletes the empty party. |
| `family_create` | `name` | Create a uniquely named family and become boss; name is 3–32 Unicode characters, case-insensitively unique. |
| `family_invite` | `target_id` | Boss/captain invites a player without family membership. |
| `family_accept`, `family_decline` | `group_id` | Accept/decline the actor's incoming invitation. Acceptance rechecks current inviter rank, expiry, blocks against all members, and family capacity. |
| `family_rank` | `target_id`, `rank` | Boss promotes/demotes another member to `captain` or `member`; clients cannot assign `boss` through this action. |
| `family_kick` | `target_id` | Boss removes any other member; captains remove members only. |
| `family_transfer` | `target_id` | Boss transfers leadership to an existing member and becomes captain atomically. |
| `family_leave` | none | Member/captain leaves; boss must transfer or disband first. |
| `family_disband` | none | Boss deletes a family with an empty vault. |
| `vault_deposit` | `amount`, `request_id` | Any family member transfers owned character coins into the shared vault. |
| `vault_withdraw` | `amount`, `request_id` | Boss/captain transfers family vault coins into the owned character. |
| `family_leaderboard` | none | Include the top 50 families by current members' total server-owned XP, descending; ties use lowercased name then UUID. |
| `chat` | `channel`, `text`; also `target_id` for `whisper` | Publish filtered text to the authorized current audience. `target_id` is forbidden for other channels. |

Social UUIDs are accepted case-insensitively and normalized to lowercase before identity, membership, and Redis-key checks. All targets must be other players with a character. Parties and families persist across socket disconnects/reconnects. A player can belong to one of each. Default invites expire after five minutes; acceptance consumes all incoming invites of the same group kind. Default party/family capacities are 4/100. Invitations reserve no slot; admission serializes concurrent accepts. Poll `list` to refresh incoming requests/invites and membership changes; there is no separate invitation push message in this phase. Group invite counts are bounded by group capacity. Blocks prevent requests/invites/acceptance and chat between those players without ejecting current group members. Muting suppresses only incoming chat. Group membership and preferences remain private to the requesting player.

All text is valid UTF-8, excludes control characters, and has no leading/trailing whitespace. `amount` is an integer from 1 through the policy's transfer maximum (default 1,000,000); it is an intent to spend coins, never a claimed balance. `request_id` is a client-generated UUID, unique per player while the family exists. Retrying the same amount/direction/family with the same key does not move coins twice; reuse with different values conflicts. Retry using the original key after an interrupted response. Transfers lock the player and atomically update both balances and an audit ledger. Vault coins and destination character balances are bounded by 9,000,000,000,000,000. Disband deletes that family's ledger and keys after its vault is empty.

Successful non-chat commands return an owner-only snapshot with the requested action:

```json
{
  "version": 1,
  "type": "social",
  "action": "list",
  "social": {
    "self_id": "00000000-0000-0000-0000-000000000001",
    "presence_available": true,
    "friends": [],
    "preferences": [],
    "party_invites": [],
    "family_invites": []
  }
}
```

Snapshot fields:

| Field | Shape/meaning |
| --- | --- |
| `friends[]` | `{player_id, character_id, name, online, status}`; status is `accepted`, `incoming`, or `outgoing`. Presence is exposed for accepted friends only; pending requests show `online:false`. |
| `preferences[]` | `{target_id, blocked, muted}` for the actor's active preferences only. |
| `party`, `family` | Optional `{id, leader_id, members, vault_coins}`; family additionally has `name` and the content-defined `base_key`. Parties expose `vault_coins:0` and have no vault operations. |
| `members[]` | `{player_id, character_id, name, rank, online}`; party ranks `leader/member`, family ranks `boss/captain/member`. |
| `party_invites[]`, `family_invites[]` | `{group_id, inviter, expires_at}`; inviter is a player UUID, expiry is an RFC3339 timestamp. Expired invites are excluded. |
| `leaderboard[]` | Only for `family_leaderboard`: `{id, name, xp, members}`; no private balance, roster, or preferences. |

Presence is an advisory Redis lease per authenticated socket, renewed every 20 seconds and expiring after 60 seconds by default. Disconnect removes only that socket's lease; overlapping sockets and process crashes cannot erase another socket's presence or leave permanent online flags. `online` is a snapshot; poll `list` for updates. `presence_available:false` signals a Redis lookup failure after a committed mutation; clients must not retry that mutation to refresh presence. Family `base_key` currently identifies a placeholder asset and grants no access to an implemented world base.

Chat channels:

| Channel | Audience |
| --- | --- |
| `zone` | Current members of the sender's authoritative zone. Houses are separate zones; the simulation supplies recipients. Zone chat requires an active world membership and is unavailable inside a mission. |
| `party` | Current members of the sender's party, across world zones/houses/missions. |
| `family` | Current members of the sender's family, across world zones/houses/missions. |
| `whisper` | Sender and the online target player's active sockets, subject to blocks/mutes. Offline targets return `social_not_found`; no offline history is stored. |

```json
{"version":1,"type":"social","social":{"action":"chat","channel":"zone","text":"Meet at the mission board."}}
```

Admission responds `{"version":1,"type":"social","action":"chat","social":{"sent":true}}`. The sender receives a chat echo through the same audience path; acknowledgement and echoes may arrive in either order. Muted/blocked recipients are silently omitted from group channels. A blocked whisper returns `social_denied`. All active sockets for an authorized player receive their private Redis inbox messages.

```json
{
  "version": 1,
  "type": "chat",
  "chat": {
    "sender_id": "00000000-0000-0000-0000-000000000001",
    "character_id": "00000000-0000-0000-0000-000000000002",
    "name": "NightRunner",
    "channel": "zone",
    "scope_id": "hub",
    "text": "Meet at the mission board.",
    "sent_at": "2026-11-17T20:00:00Z"
  }
}
```

`scope_id` is the authoritative zone ID, party/family UUID, or whispered target's player UUID. The server derives sender identity/name/time and never accepts them as chat inputs. It checks blocks/mutes/membership at send and again just before socket delivery. Zone delivery also rechecks the sender and recipient are still in that same authoritative zone. Pub/Sub delivery is best effort: disconnected, transferred, newly blocked/muted, removed, or slow recipients may miss messages. The per-socket inbox is bounded at 32; an overflow drops chat after a 100ms queue wait. No chat history/replay or guaranteed recipient receipt is promised by `sent:true`.

Defaults: text length at most 500 Unicode characters, 10 chat attempts per 10 seconds, and 60 total social commands per minute. Both budgets are shared per player across sockets/gateways. The default profanity hook masks complete case-insensitive words from `blocked_words`; the shipped vocabulary is empty and operators can configure it. Deployments can inject a `social.Filter` to transform/reject text; hook failures or invalid output fail closed with `chat_filtered` and publish no text. Clients render received text as plain text. Reports are persisted separately and have no public report-list endpoint.

Social error codes: `invalid_input`, `social_denied`, `social_not_found`, `social_conflict`, `social_full`, `insufficient_funds`, `rate_limited`, `chat_filtered`, and `service_unavailable`; zone chat without membership returns `not_joined`. An unavailable Redis presence heartbeat ends the session so it can reconnect later. Dependencies and upgraded sockets are drained during normal gateway shutdown. The current deployment has one world/mission owner; Redis shares presence, limits, and private inbox delivery, not cross-gateway world simulation.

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

### `GET /api/v1/skills`

Returns HTTP 200 with the immutable skill catalog (`categories` and the full `skills` list from `content/skills.json`). No authentication is required; it is read-only content a client renders into the skills panel.

### `GET /api/v1/characters/{character}/skills`

Requires `Authorization: Bearer <access JWT>`; `{character}` must be the authenticated player's own character. Returns HTTP 200 with the character's progression derived from the authoritative XP curve:

```json
{"level":3,"xp":420,"points":1,"ranks":{"steady_hands":1},"next_xp":480,"spent":1}
```

- `level` is derived from persisted XP (never client-supplied) and reconciles the stored column.
- `points` is unspent skill points: one per level minus ranks spent.
- `ranks` maps skill id → purchased rank; a never-purchased character returns `{}`.
- 404 `not_found` when the character does not belong to the account; 401 without a valid access token.

### `POST /api/v1/characters/{character}/skills/rankup`

Requires `Authorization: Bearer <access JWT>` and body `{"skill":"steady_hands"}`. Atomically spends one skill point to purchase one rank of the skill, validated server-side against `max_level`, `unlock_level`, and available points, inside a transaction that locks the character row. Returns HTTP 200 with the same view as `GET /api/v1/characters/{character}/skills`. Rejects 400 `invalid_input` for unknown skills, a skill already at max rank, no points available, or an unmet unlock level; 404 `not_found` for a foreign character. A client can never assert XP, levels, or point totals — only the effect the server already applies.

### Account errors and rate limits

Errors have the shape:

```json
{"error":{"code":"invalid_input","message":"Invalid request fields."}}
```

| HTTP status | Code | Meaning |
| --- | --- | --- |
| 400 | `invalid_input` | Invalid fields, JSON, skill, or connection address. |
| 401 | `unauthorized` | Missing/invalid access token, bad credentials, expired refresh token, or replay. |
| 404 | `not_found` | Character was not found (skills endpoints). |
| 409 | `conflict` | Duplicate email, character, or character name. |
| 413 | `body_too_large` | Request exceeds 8192 bytes. |
| 415 | `unsupported_media_type` | POST requires JSON. |
| 429 | `rate_limited` | Shared authentication request allowance exhausted. |
| 503 | `service_unavailable` | Dependency unavailable or bounded password workers busy. |

All four authentication routes share a Redis-backed limit per direct connection IP, default 10 requests in a one-minute window starting with the first request. Invalid requests count too. `Forwarded` and `X-Forwarded-For` are ignored; behind a proxy, clients share the proxy's allowance. HTTP 429 and 503 include `Retry-After` in seconds. Redis failures fail closed with HTTP 503. Character routes require authentication but do not consume this auth allowance.

## Realtime world (Phase 2)

`GET /api/v1/ws` upgrades to WebSocket using `Authorization: Bearer <access JWT>` for native clients, or the Phase 11 browser subprotocol handshake below. Refresh tokens and tokens in URLs are rejected. The account must already own a character; its identity comes from the database. Origin-bearing requests must match the gateway origin. Connections close at access-token expiry; reconnect with a refreshed access token.

All frames are UTF-8 JSON text with `version: 1` and `type`. Send only the fields shown below. Unknown fields, invalid types, trailing JSON, and unsupported versions are rejected. Movement uses horizontal `x`/`z`; entity IDs are character IDs. No client position, speed, identity, progression, or reward is accepted.

Phase 11b adds server-only `yaw` to every world entity in snapshots, additions and
updates (including cached appearance-free updates). It is radians around the
vertical axis, with zero facing negative Z, derived from accepted nonzero movement
as `atan2(-move.x, -move.z)`. Stop and expired inputs retain the last facing;
turning against a bound still publishes a facing change. Clients cannot send yaw.
This is additive in version 1; existing native clients ignore the extra field.
The browser interpolates remote positions and facing 100 ms behind its receive
clock, taking the shortest angular path and freezing at the latest stale sample.
Mission messages keep their existing position schema; their facing is derived
from successive authoritative positions in the browser.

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

Every 50 ms (20 Hz) the server advances positions by at most content-defined speed × 0.05 seconds, resolves the swept player circle against zone colliders with wall sliding, and clamps the center to zone bounds. Interest queries and `delta` messages run at the zone's declared `snapshot_hz` (default 5 Hz, one update every 200 ms). The value must be a positive divisor of 20 and is included in the initial snapshot. Inputs and simulation remain at 20 Hz. Extra inputs never increase movement speed; delayed ticks do not catch up movement. Tick numbers increase globally within a gateway process and reset on restart. `last_seq` acknowledges the most recent applied direction. The spatial grid includes only entities within the receiver's content-defined interest radius, including self. An entity entering interest appears in `added`, a changed visible entity in `updated`, and an entity leaving interest or disconnecting in `removed`. Apply those lists to the snapshot. Empty lists may be omitted; even an empty delta confirms snapshot cadence. Tick numbers can therefore advance by multiple simulation steps between deltas.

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

## Wardrobe and skins (Phase 3)

These additive version-one operations use the authenticated `/api/v1/ws` connection. Identity comes exclusively from the access JWT. `list_inventory` is available before joining; all other wardrobe operations require the socket's unique active character membership, otherwise `not_joined`. The five-second initial join deadline still applies. Appearance mutations also require the Phase 4 house-mirror/clothing-store location check below.

```json
{"version":1,"type":"list_inventory"}
{"version":1,"type":"equip","item_id":"canvas_cap"}
{"version":1,"type":"unequip","slot":"head"}
{"version":1,"type":"save_preset","preset_id":1,"name":"Street clothes"}
{"version":1,"type":"load_preset","preset_id":1}
{"version":1,"type":"apply_outfit_set","outfit_id":"town_day"}
```

Each operation accepts exactly the shown fields, subject to the existing 4096-byte frame limit and token-bucket allowance. `equip` takes an owned catalog ID (1–128 bytes); the server derives its slot. Valid slots are `head`, `top`, `bottom`, `shoes`, `accessory`, `vest`, `full_skin`. Full skins clear all other slots; slot clothing removes the full skin. Empty-slot unequip and repeated equip/load are idempotent. Preset IDs are integers 1–5; saving replaces that number with a snapshot of the current server outfit. Names are trimmed, contain 1–32 Unicode characters, and exclude newline, carriage return, and NUL. Presets cannot contain client-supplied outfits. Loading checks all saved items still belong to the player before making any change. `apply_outfit_set` takes a content-defined outfit-set ID (1–64 bytes) from `content/outfits.json`; it validates that every referenced item still belongs to the player and atomically applies the full look, sharing the same mirror/store location gate as `equip` and `load_preset`. Sets never contain client-supplied outfits.

All successful operations reply privately to their owner with `type: wardrobe`, `action` equal to the request type, and a complete wardrobe state:

```json
{"version":1,"type":"wardrobe","tick":0,"last_seq":0,"action":"equip","wardrobe":{"items":[{"id":"canvas_cap","name":"Canvas Cap","slot":"head","rarity":"common","asset_key":"wardrobe/head/canvas_cap","unlock_source":"shop","starter":true}],"equipped":{"head":"canvas_cap"},"presets":[{"preset_id":1,"name":"Street clothes","outfit":{"head":"canvas_cap"}}],"appearance_version":2}}
```

The example abbreviates inventory: new accounts receive five catalog-declared starter clothes on first access; other items require a trusted mission/shop/event grant. There is no public grant message. Inventory contains only owned items and metadata, ordered by slot/ID. Unset slots are omitted from `equipped`; empty state uses `{}` and empty inventory/presets use `[]`. Versions start at 1, persist across reconnect/restart, and increment only for actual equipped-outfit changes. Save/list do not change the version. Rarities are `common`, `uncommon`, `rare`, `epic`, `legendary`; unlock sources are `mission`, `shop`, `event`.

Initial `snapshot.entities` and `delta.added` include `appearance_version` plus an `appearance` object mapping equipped slots to catalog asset keys (empty outfit: `{}`). `delta.updated` always includes the current version, but only includes `appearance` if that observer's last visible version differs. Position-only changes therefore retain the previously received appearance. A changed outfit reaches nearby players on the next publication tick, even if the character is stationary. Interest exit removes cached entity state; re-entry includes the full current outfit.

```json
{"id":"<character ID>","name":"NightRunner","position":{"x":0,"z":0},"appearance_version":2,"appearance":{"head":"wardrobe/head/canvas_cap"}}
```

Appearance includes public asset keys only; inventory and presets never appear in another player's entity. Clearing an outfit sends the next version with `appearance:{}`. The development state feed also includes full appearance for its public entities. Realtime `error` frames add `item_not_owned` (unknown or foreign item), `preset_not_found` (no owned preset at this number), and `service_unavailable` (wardrobe dependency failure). Semantic failures leave the socket usable. Invalid fields, preset range, unsupported operations, supplied player IDs/positions/appearance/grants, or malformed frames use existing `invalid_input` handling; invalid frame format closes the socket. After uncertain results or reconnect, list inventory to obtain committed state.

## Houses (Phase 4)

These version-one messages require an active authenticated membership. The server provisions one persistent home per account from `HOUSES_CONTENT_DIR` (default `content/houses`). After the initial public-zone snapshot/clock, it sends `house` with `action: home`. Home IDs are server-issued player UUIDs; invitation/kick targets are online character IDs, never a supplied acting-player identity.

```json
{"version":1,"type":"enter_house","home_id":"<server-issued home ID>"}
{"version":1,"type":"exit_house"}
{"version":1,"type":"invite_house","target_id":"<online character ID>"}
{"version":1,"type":"kick_house","target_id":"<visiting character ID>"}
```

Each accepts exactly the shown fields. IDs contain 1–64 bytes. Entry requires the server-owned position to be within the layout's exterior door circle in its public zone. The owner enters freely; a guest requires an invitation from that home's authenticated owner. Invitations expire after five minutes, are consumed on entry, and permit at most eight simultaneous visitors plus the owner. At most eight unexpired pending invitations are retained per home. Owners may invite/kick while joined anywhere. Kicking requires the target to be visiting the acting player's home. Exit requires proximity to the interior exit circle. Nested house entry and direct `join_zone` to any `house:` instance are rejected.

House responses carry `type: house`, `action`, and `house: {home_id, owner_id, layout_id, layout, visitors?}`. `layout` is the content layout object: `id`, `name`, `starter`, `zone_id`, `door: {position,radius}`, `min`, `max`, `spawn`, `exit: {position,radius}`, `mirror: {position,radius}`, `speed`, and `asset_key`. Coordinates are horizontal x/z; radii are inclusive. `visitors` lists current guest character IDs and may be omitted when empty. This contains no inventory, presets, email, or credential data.

```json
{"version":1,"type":"house","tick":42,"last_seq":0,"action":"entered","house":{"home_id":"<home ID>","owner_id":"<owner character ID>","layout_id":"starter_home","layout":{"id":"starter_home","name":"Town apartment","starter":true,"zone_id":"hub","door":{"position":{"x":0,"z":0},"radius":2},"min":{"x":-8,"z":-8},"max":{"x":8,"z":8},"spawn":{"x":0,"z":0},"exit":{"position":{"x":0,"z":0},"radius":2},"mirror":{"position":{"x":1,"z":0},"radius":2},"speed":4,"asset_key":"houses/starter_home"}}}
```

Actions are `home` (own home on public join), `invited` (target invitation), `invite_sent` (owner acknowledgment), `entered`, `exited`, `kicked`, `kick_sent` (owner acknowledgment), and `owner_left` (forced guest return after owner leave/disconnect). The two owner acknowledgments include top-level `target_id`. Invitation and acknowledgment messages leave zone state unchanged. A transfer sends the house event, a fresh `snapshot`, then `world_time` on the same socket. Replace the old entity set with that snapshot. Interior `zone_id` is `house:<home ID>`; interest/movement/bounds and the shared clock apply independently in each instance. Sequence numbers continue across transfers, while direction resets to zero. Public return restores the server-saved exterior position and current appearance, including changes made inside. Reserved exterior capacity guarantees exit/kick return slots. Old queued zone frames are discarded; a frame already being written may precede the transfer event.

`equip`, `unequip`, and `load_preset` must be admitted while within a house mirror circle or a `clothing_stores` circle in `content/world.json`. Guest access to a mirror is allowed. The server checks live membership/position and still validates item/preset ownership in PostgreSQL. If location changes after admission, the already authorized mutation may finish. `list_inventory` and `save_preset` do not change appearance; listing remains available before joining, and saving requires membership. A denied mutation leaves persisted outfit and appearance version unchanged.

| Code | Meaning |
| --- | --- |
| `not_joined` | Active membership required. |
| `house_unavailable` | Missing/offline home, nested entry, unavailable target, or exit outside an interior. |
| `out_of_range` | Too far from the relevant exterior door or interior exit. |
| `invitation_required` | No unexpired invitation to that home. |
| `not_house_owner` | Kick target is not visiting the acting player's home. |
| `house_full` | Eight visitors or pending invitations already present. |
| `wardrobe_location_required` | Appearance mutation outside a mirror/store circle. |
| `service_unavailable` | Persistent home/wardrobe lookup failed. |

Semantic failures keep the socket usable; malformed or forged fields follow the existing invalid-frame closure rules. Owner leave/disconnect revokes invitations, returns all guests, and reclaims empty interiors. Guest disconnect frees capacity and invalidates its invitations. The owner may exit while guests stay; later owner leave/disconnect still returns them. Home ownership and outfits persist across restart; invitations, occupancy, and positions are ephemeral. Friendship management belongs to Phase 8; explicit owner invitation grants access in this phase.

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

## Missions (Phase 5, additive version 1)

`GET /api/v1/missions` requires the access JWT in `Authorization: Bearer <token>`, an owned character, and no query parameters. It returns `{version:1,time:<WorldTime>,missions:[<Definition>]}` with `Cache-Control: no-store`. Definitions are filtered by the current server clock phase and the database character's level. The board exposes the JSON graph/geometry/rewards needed to render gameplay. Implemented solo, partner, and group missions appear at their required level and phase. Missing/invalid/refresh credentials return 401, a missing character 409, and storage failures 503. Start rechecks admission, so an old board cannot bypass level/time requirements.

On the authenticated WebSocket:

| Client type | Required fields besides version/type | Meaning |
| --- | --- | --- |
| `mission_start` | `mission_id` (1–64 bytes) | Start a board mission from a joined zone/house. Releases that membership, including normal house guest cleanup. |
| `mission_ready` | none | Advance lobby to briefing; the server starts running after the content briefing timer. |
| `input` | `move`, `seq`; optional `jump` | During running, route existing direction intent to the private instance. Sequences increase within this run and survive reconnect. |
| `mission_interact` | `step_id` (1–64 bytes) | Complete an available interact step if the server position is within its radius and role/dependencies permit it. |
| `mission_leave` | none | Abandon an unfinished run (no rewards), or release a terminal result. |

Clients cannot send player/character/run identities, positions, rewards, completion flags, or extra/null fields. Mission inputs use the existing frame limiter. Movement runs at 20 Hz, normalizes diagonals, clamps to JSON bounds/speed, and expires after 250 ms without fresh input. Extra frames never add movement. Reach steps complete automatically from the server position; interact steps require an admitted intent. Repeated completed interactions during running are idempotent.

The server sends `{"version":1,"type":"mission","tick":0,"last_seq":0,"mission":<State>}`. The outer tick/sequence fields belong to world messages; mission tick/acknowledgment is inside `mission`. Private `State` contains `run_id`, `mission_id`, `lifecycle`, `tick`, `last_seq`, `position`, `role`, `zone`, `objectives`, `remaining_ms`, `time`, optional `failure`, and optional `rewards`. Each objective includes its content step fields and derived `state: locked|available|complete`. Snapshots publish at 5 Hz and on lifecycle/interaction changes. Success includes the committed reward receipt; clients do not claim rewards.

Lifecycle is `lobby -> briefing -> running -> success|fail -> cleanup`. Lobby timeout, running time limit, and disconnect grace are content-defined milliseconds. Failures are `abandoned`, `lobby_timeout`, `time_limit`, `disconnect_timeout`, or durable `server_restart`. Successful settlement retries database failures before publishing success; the completion decision is frozen while retrying. Cleanup removes goroutines/leases after `cleanup_ms`, retaining durable history and receipts. A cleanup frame permits the client to send `join_zone` within the usual five-second join deadline. Wardrobe mutations and house actions are unavailable during a mission because the socket has no world membership; inventory listing remains permitted.

Reconnect authenticates the same owned character and automatically resumes the retained instance without `join_zone`, including server position, acknowledged sequence, objectives, or a retained terminal result. One connection lease per player is permitted; a concurrent socket receives `mission_active` and closes. Disconnect immediately clears movement; an old lease cannot detach its replacement. Restart cancels unfinished runs; committed rewards remain. Mission instances are owned by one gateway process.

Mission errors are `mission_unavailable` (unknown/unimplemented type, unmet admission, or instance capacity), `mission_active`, `mission_not_found`, `mission_state`, `objective_unavailable`, `invalid_sequence`, and `service_unavailable` for storage failures. Starting without a joined membership returns `not_joined`. Ordinary `leave` applies only to world membership; use `mission_leave` to release a mission.

### Mission NPCs and animation hints (additive version 1)

The private `State` also carries `enemies` — the server-owned population of the
instance. Beyond hostile guards (`kind: "guard"`), missions may ship live
**civilian NPCs** (`kind: "civilian"`). Both are replicated as ordinary entities
with `position`, `movement`, `yaw`, `health`, and optional `appearance`. Entities
are additive in version 1; existing clients ignore any field they do not use.

Every NPC entity carries two server-derived, read-only animation fields,
documented in `docs/ai-design.md` section 12:

| Field | Values | Meaning |
| --- | --- | --- |
| `entity.ai_state` | one FSM state name | `idle`, `patrol`, `investigate`, `flee`, `chase`, `attack`, `take_cover`, `dead` — the agent's live decision state |
| `entity.anim_hint` | coarse pose | `idle`, `walk`, `alert`, `death` — the clip clients should play so animation is **data-driven, never simulated client-side** |

Clients ignore `ai_state`/`anim_hint` when absent (players and companions); they
only apply the hint for non-player entities. `anim_hint: "alert"` maps to the
aim/ready pose in both the Godot and browser rigs; moving NPCs publish
`walk`; dead NPCs publish `death`.

Civilians cannot be `eliminate` targets (that is a content validation error),
never take damage, and persist for the whole run. They patrol their authored
route and flee when gunfire is heard near them. Guards keep their existing
combat behaviour and replication.

## Partner missions (Phase 6, additive version 1)

The authenticated board also includes playable partner definitions at their required level/world phase. `night_delivery` is available only at night. All pairing commands require an owned character joined to a zone; successful admission transfers that socket into a private mission.

| Client message | Additional fields | Meaning |
| --- | --- | --- |
| `mission_queue` | `mission_id` | Join the oldest available queue entry or wait for a partner. |
| `mission_invite` | `mission_id`, `target_id` | Invite a known friend's character; only that character may accept. |
| `mission_accept` | `target_id` | Accept the pending invitation from this inviter character. |
| `mission_revive` | none | Revive the other participant within the content revive radius. |
| `mission_ping` | none | Mark the sender's server position for five seconds; one-second cooldown. |

Every frame includes `version: 1` and `type`. Extra fields on partner commands, including positions, roles, run IDs, reward/bonus claims, NPC choices, or revive targets, are invalid. Solo missions continue using `mission_start`. Both humans send `mission_ready`; a ready player waiting alone receives an NPC infiltrator after 30 seconds. The board response adds `invitations: [{mission_id, inviter_id, expires_unix_ms}]`, containing only pending invitations addressed to its authenticated character. Accepted, expired, or canceled invitations disappear. Invites use known character IDs until the Phase 8 friendship system exists. Queue/invitation entries are bounded by active-instance capacity. Failed/left/disconnected entries clean up with the mission, and completed pairing consumes the entry. Night/level admission is rechecked at pairing and briefing. Starting at night does not require finishing before dawn.

Partner `mission` snapshots retain the solo fields. `run_id` identifies the shared team; per-human durable run IDs are internal. `position`, `role`, and `last_seq` belong to the receiving human. Added fields:

- `participants`: `{character_id, role, position, npc, connected, ready, downed}` for each human/NPC. NPC ID is `npc_partner`, scoped to this team.
- `match_remaining_ms`: remaining wait while alone in the lobby.
- `downed_remaining_ms`: shared earliest downed deadline; omission means nobody is downed.
- `pings`: `{character_id, position, expires_unix_ms}`, shared within the team only.
- `teamwork_bonus`: true after the server confirms the earned proximity bonus. `rewards` is the receiving human's committed total.

Graph steps can include `support_step`, `both`, and `down_on_complete`. Infiltration requires the other live connected role to remain at its support checkpoint. Handoff requires both live connected participants inside the checkpoint radius. A security-trap step downs the completing role once. Downed players cannot move, interact, or revive; nearby live partners can revive. The shared content timer fails all humans if revival is too late. Direction inputs retain the speed/bounds/sequence/staleness rules independently per participant.

A socket reconnect resumes its own position, role, sequence, and downed state; only one current lease is allowed per human. Disconnect stops that human's movement and starts the shared failure grace. Any abandonment fails the unfinished team. `mission_leave` after success/failure releases the whole team and sends `cleanup` to attached humans; each may join a zone again. Shutdown cancels all ticks, and restart fails unfinished durable runs while preserving committed receipts. NPC movement, interactions, and revives use the same authoritative checks and never create database accounts or rewards.

## Group missions (Phase 7, additive version 1)

The authenticated board includes `operation_blackout` at night. Group commands require the same joined owned character and strict frame validation as solo/partner commands.

| Client type | Required fields besides version/type | Behavior |
| --- | --- | --- |
| `mission_group_create` | `mission_id`, `player_count` (integer 8–20) | Create a shared lobby with this exact roster size; the initiator occupies the first slot. |
| `mission_group_join` | `run_id` (server-created group ID, 1–64 bytes) | Join an existing lobby with an open slot. Night and owned level are rechecked. |
| `mission_ready` | none | Mark this connection's participant ready; briefing waits for the full connected, ready roster. |
| `input` | `move`, `seq`; optional `jump` | Supply direction intent to the participant's independent authoritative movement/acknowledgment. |
| `mission_interact` | `step_id` | Request an eligible role task within its server-validated radius. |
| `mission_leave` | none | Abandon the unfinished group or release a terminal group result for everyone. |

Example creation: `{"version":1,"type":"mission_group_create","mission_id":"operation_blackout","player_count":20}`. Share the returned `mission.run_id` with other players, who send `{"version":1,"type":"mission_group_join","run_id":"<group ID>"}`. This ID admits a new owned participant; it does not authorize commands on existing participants. Positions, roles, squads, contribution scores, completions, and reward claims are never client fields. Solo/partner entry commands cannot start a group. There are no NPCs or social-system dependencies.

Group `mission` snapshots retain the existing private fields and add:

- `participants[].squad`: one-based join-order squad, up to four members. Roles cycle through content `hacker`, `medic`, `scout`, `breacher`; the final squad may be partial. `participants[].contribution` exposes server points and may be omitted while zero. Each receiver's `position`, `role`, and `last_seq` remain private to that receiver.
- `group`: `stage` (`power|breach|escape`), frozen `player_count`, ordered `district_required` (four entries corresponding to `group.power_steps` in content), `hold_required_ms`, `hold_progress_ms`, and `actions_required`. It also declares `simulation_hz:20`, `snapshot_hz:5` and measured `running_ticks`, `simulation_seconds`, `max_tick_gap_ms`, `max_work_ms`. Cadence measures running ticks until extraction completes; work measures movement/objective/publication processing, excluding database settlement.
- `objectives[]`: compact progress entries containing `id`, `state`, `required`, and optional `contributors`. Resolve immutable titles, geometry, kinds, stages, roles, and dependencies from the mission definition returned by the board; group snapshots do not repeat that graph. Counts represent required distinct role/extraction actions, or district occupancy. Objective state adds `contributed` when this receiver has done its action but teammates are still needed. Dependencies unlock only after the shared objective is `complete`.

All four power circles must simultaneously meet their occupancy requirement continuously for the scaled hold duration. The whole roster is divided as evenly as possible among districts; missing occupancy resets all provisional hold progress/points. Distinct role contributors complete the vault tasks; `floor(player_count/4)` contributions are required per task. Every participant must individually reach extraction. Repeated interactions/reach ticks award no additional points.

A completed simultaneous hold tick awards the JSON point rate, and each unique role/extraction action awards the JSON action score. On success, each human's base XP/coins plus capped contribution increments, item drops, receipt, and frozen group scores commit in one transaction. Success frames contain that receiver's original committed reward receipt. The 15-minute timer uses server elapsed time and is checked before late inputs/interactions. Admission is rechecked at briefing; a night-started operation may finish after dawn.

Each instance simulates at 20 Hz and publishes at 5 Hz, on lifecycle/role completion, and to a new/reconnecting participant. Lobby membership/readiness updates reach existing participants on the periodic cadence. Bounded queues detach only a slow participant; disconnect stops that participant and starts the shared content grace timer. Reconnect resumes the same role/squad/contributions/sequence with one current lease; an outsider cannot attach to that slot. Any abandonment or elapsed disconnect grace fails the entire unfinished group. `mission_leave` after success/failure sends cleanup and releases every membership; connected clients can rejoin the open world. Shutdown cancels ticks; restart fails unfinished durable runs and preserves committed receipts. Errors use the existing mission codes, including `mission_unavailable`, `mission_not_found`, `mission_active`, `mission_state`, `objective_unavailable`, and `invalid_sequence`.

Commands sent before observing success may still be pending when another participant releases the group. Their `mission_state`, `objective_unavailable`, `mission_not_found`, or `not_joined` replies can precede the receiving socket's cleanup frame. Once every participant has observed committed success, the acceptance bot drains those replies and still requires cleanup for the same group. Missing membership during gameplay, unexpected errors, and socket disconnects remain failures.
# Phase 10 transport hardening (version 1)

Message shapes and version remain unchanged. All client JSON requires unique
lowercase keys, non-null values, valid UTF-8, one object with no trailing value,
and at most sixteen nested containers. Unknown or message-inappropriate fields
remain errors; duplicate fields, including escaped spellings of the same key,
and differently cased fields are invalid even when their final values would be valid.
REST returns `400 invalid_input`; invalid WS intent returns `invalid_input` then
closes with policy violation (1008). Existing byte/frame limits still apply.

All `/api/v1/` requests share a per-IP Redis quota, default 300 per minute, including
WS upgrade attempts and character/board requests. Authentication retains its
additional quota. Exhaustion returns HTTP `429 rate_limited` with `Retry-After`;
unavailable quota storage returns `503 service_unavailable`. For versioned API
requests, the gateway trusts exactly one proxy client IP only from
`TRUSTED_PROXY_CIDRS`; invalid/missing headers from a trusted peer return
`400 invalid_input`. Untrusted forwarding is ignored. Local health/metrics routes
need neither forwarding headers nor API budget storage.

WebSocket admission additionally caps global sockets at `WS_MAX_CONNECTIONS`
(default 1024) and simultaneous sockets per authenticated player at
`WS_MAX_PER_PLAYER` (default 2), before character lookup. Exhaustion returns HTTP
`429 rate_limited` before upgrading. Disconnect and failed upgrades release slots.
The existing frame token bucket, join deadline, JWT expiry, and fixed-tick movement
rules remain in effect. `/metrics` is an operational Prometheus scrape, described
in `docs/operations.md`; it contains no gameplay protocol messages or client state.

## Browser playtest (Phase 11, additive version 1)

`GET /play` serves the embedded HTML client; its dependency-free CSS and ES modules
are under `/play/assets/`. The launcher links to it in all environments. It uses
the account APIs above with bearer headers and holds each tab's tokens in memory.
Refresh rotation is serialized, an uncertain refresh requires login, and sockets
reconnect before access expiry. Reloading a tab requires login. Use distinct
accounts for two simultaneous playable characters.

Browsers cannot set an Authorization upgrade header. They offer exactly these two
ordered WebSocket subprotocols on `/api/v1/ws`, with no query parameters:

```javascript
new WebSocket(socketURL, ["mission.v1", "bearer." + accessToken]);
```

The second protocol carries the existing access JWT in the request's
`Sec-WebSocket-Protocol` header. The server validates the same signature, token
purpose, expiry, owned character and connection quotas as native authentication.
Browser handshakes require a non-null HTTP(S) Origin matching the request host,
with no origin credentials, path, query or fragment. Missing/foreign origins,
extra/reordered protocols, URL tokens and mixing Authorization with subprotocols
return 401 before upgrading. The upgrade selects and echoes **only `mission.v1`**;
it never echoes the bearer credential. Native clients continue using the existing
Authorization header without offered subprotocols. Use HTTPS/WSS in deployment.
All existing gameplay frame shapes and server authority remain unchanged.

The browser's **Play as guest** button performs normal registration and login
with a cryptographically generated `guest-<random>@guest.invalid` email and
64-character random password, then creates a random `Guest_<random>` character.
Players supply no credentials or name. This is a guest entry UI, using the same
authenticated accounts, quotas, starter inventory and server-owned homes as
regular play; there is no anonymous endpoint or authentication bypass. Credentials
are discarded after setup and tokens stay in memory. Reload/logout ends access
to that guest's progress; database records persist. Failed/cancelled setup revokes
an issued token family on a best-effort basis. Production HTTPS (or localhost)
provides the Web Crypto API; no protocol message shape/version changes.

### `GET /api/v1/play/content`

Requires `Authorization: Bearer <access JWT>` and no query parameters. Returns
`{version:1,world:<configured WorldContent>,hub:<decoration JSON>,missions:[<Definition>]}`
with `Cache-Control: no-store`. Invalid/missing/refresh credentials return 401 with
the account error envelope; the existing shared versioned API quota applies.
`world` includes the gateway's actual zone bounds/speeds/store circles, colliders,
reserved roads/interaction points, collision settings, and clock thresholds. `hub` comes from `BROWSER_HUB_CONTENT_PATH` (default
`content/client_hub.json`); it contains the mission-board marker. Solid-object
placements and dimensions come from `world.zones[].colliders`, shared with the server.
`missions` contains the loaded catalog graphs for rendering a running group after
reconnect, even when the time-filtered board hides its definition after dawn.
These are immutable metadata, with no player, occupancy, invitation, inventory,
credential or live instance state. Rendering metadata does not grant admission:
the UI lists only the authenticated filtered `/api/v1/missions` board and the
server rechecks all starts/joins. Houses use their server-issued live layouts;
inventory uses owner-only wardrobe replies. No debug routes supply gameplay.

The browser sends normalized direction intent at 20 Hz, bounds pending prediction
to eight inputs, reconciles against server acknowledgment/position, and stops
prediction on stalled feedback. Transfers clear old entities/pending directions
and preserve increasing sequence numbers; new memberships reset them. Mission
reconnect waits briefly for automatic resume before joining town inside the
five-second deadline. Remote entities interpolate with a 200ms delay and freeze
when samples are stale. Minimap positions follow the same interest-filtered feed.
Clock/ambient lighting interpolate server samples using monotonic elapsed time.
Chat uses literal text and keeps at most 200 local lines.

Touch thumbstick and standard-mapped browser controllers send the same normalized
20 Hz `input.move` direction intent as keyboard play. Camera orbit/zoom and menu
focus are local visuals. Analog sticks have a radial deadzone; combined inputs
remain bounded to unit length. Panels, text entry, results and hidden/unfocused
tabs stop movement. Touch cancellation, controller disconnect/switch and zone
transfers clear held inputs; after reset the controller must return to neutral.
Touch/face-button interactions reuse existing home, wardrobe and mission commands
and retain all server checks. No phone/controller-specific protocol messages.


## Hub collision (Phase 11e, additive version 1)

`input` contains `{version:1,type:"input",move:{x,z},seq}` with an optional boolean `jump` intent (see Jumping below). Clients send direction intent only; collider IDs, hit claims, positions and collision bypass flags are never inputs. World `snapshot` and `delta` replies add owner-only `self_position:{x,z}` on every publication, including stationary wall contact and otherwise empty deltas. This is the current authoritative center position, acknowledged by the existing `last_seq`. The entity arrays/appearance/yaw, interest filtering, cadence, lease, sequence and speed rules remain in effect. Older clients may ignore the additive field. It lets roaming bots cheaply observe blocked movement; the browser reconciles from it and replays pending inputs through the same collision rules. Mission state shapes remain unchanged.

The authenticated play-content response supplies these optional world-zone fields:

Buildings, cars, crates and fences use boxes; trees, lamps and benches use circles.
Content validation rejects a shape that does not match its renderer kind.

| Field | Meaning |
| --- | --- |
| `player_radius` | Player-circle radius in metres; hub default 0.4. |
| `collision_cell_size` | Static-collider spatial-grid cell size in metres; hub 8. Separate from the interest grid. |
| `colliders[]` | `{id,kind,shape,position,size?,radius?,yaw?,height,color,gap?}`. IDs are unique within a zone. |
| `roads[]` | `{position:{x,z},size:{x,z}}`, nonblocking axis-aligned road rectangles used by both renderer and validator. |
| `interaction_points[]` | `{position:{x,z},radius}`, reserved approach space for M/H and other hub interactions; clothing stores retain their existing dedicated circles. |

`shape` is `box` or `circle`. Box `size` is full x/z width/depth; circles use `radius`. `yaw` is radians with the Three.js Y rotation convention: local `(x,z)` becomes `(x*cos(yaw)+z*sin(yaw), -x*sin(yaw)+z*cos(yaw))`. `kind` identifies the procedural renderer object: `building`, `tree`, `lamp`, `bench`, `car`, `crate`, or `fence`. `height` is metres above ground; `color` is six hexadecimal digits. Heights/colours do not change horizontal collision. The same metadata renders every solid hub object; the board/store/home interaction markers remain nonblocking.

A box building may declare `gap:{side,offset,width,depth}`. Side is local `front` (+z), `back` (-z), `left` (-x), or `right` (+x). Offset runs along that edge from its centre; width/depth carve a rectangular door recess from the footprint. Both solvers split the footprint into the same solid rectangles, and the renderer leaves the corresponding opening. The shipped gap width is 1.6 m, depth 1.8 m. This phase permits the doorway recess; shared rooms and through-building entry belong to Phase 11f.

Movement normalizes intent, divides a tick into steps of at most half the player radius per axis, and sweeps X then Z against an exact circle/rounded-box boundary in stable content order. Swept contact prevents tunnelling through thin or rotated walls; the unblocked axis continues for sliding. Collision-enabled zone speeds are limited to 40 m/s at content validation; shipped hub speed remains 6 m/s. Circle radius, geometry, gaps and index dimensions are bounded and validated. Solid shapes must stay in bounds, clear spawn/interaction circles and house doors, and leave reserved roads clear with player-radius clearance. Hub colliders are immutable for a running gateway; content changes require restart. Private homes explicitly discard inherited public-hub colliders. There is no player-versus-player blocking in this phase.

The browser owns a collision index per current zone and uses it for immediate prediction and pending-input replay. `~` shows the FPS diagnostics; its **Colliders** checkbox draws the same split footprints as wireframes. This is a local visualization and sends no gameplay command. Roaming bots choose another seeded direction after two seconds without meaningful authoritative movement; periodic direction changes remain available.


## Phase 11f shared building metadata

World-zone configuration adds `building_ids`, resolved from `content/buildings/<id>.json` relative to `WORLD_CONTENT_PATH`. Authenticated play content publishes `buildings` with title/kind, world position, full x/z footprint, Y yaw, one floor, wall thickness/height, colours, roof and door/window openings. Each opening uses `{side,position:{along,y},size:{width,height}}`; sides are local front (+z), back (-z), left (-x), right (+x). Generated wall colliders use the existing box schema plus `source:<building ID>`. They replace the selected solid footprints; door gaps pass, while ground-level window sills block. Movement, entity replies, input intent and zone membership remain version one and unchanged. Shared rooms do not use `join_zone` or house transfers. Door slides, roof fading and camera avoidance are local visuals.

## Phase 11g furniture metadata

Phase 11g adds an optional `interior_id` to building files. It references
`content/interiors/<id>.json`, containing `id`, `building_id`, `light_color` and
`furniture`. The authenticated response includes the resolved furniture on each
building. Objects declare `id`, `type`, `title`, local 3D `position`, Y `rotation`,
3D `size`, `colors:{body,trim,detail}`, and `collision:{offset:{x,z},size:{x,z},height,solid}`.
Optional `interaction:{kind,position:{x,z},radius,seats?}` uses `wardrobe`,
`missions` or `seat`; seat entries contain `id`, local `position:{x,z}` and `yaw`.
Generated solid furniture boxes use the existing collider schema with `source`
equal to the building ID. Store mirror and briefing interaction circles are
derived from these definitions; content metadata grants no inventory or rewards.

### Shared sitting (Phase 11g, additive version 1)

```json
{"version":1,"type":"furniture_interact","target_id":"cafe:cafe_sofa:left"}
{"version":1,"type":"furniture_stand"}
```

These strict intent envelopes require an authenticated world membership.
`target_id` is `<building ID>:<furniture ID>:<seat ID>` (1–128 bytes). The server
checks that the target belongs to the current zone, the player is inside its
building, within its authored interaction radius, and the seat is free. One
player occupies a chair; sofa seats are reserved separately. The server sets the
clear ground anchor and facing; clients cannot supply positions, poses or yaw.
Standing is idempotent. Nonzero movement, transfer, leave, disconnect and mission
admission release the seat. Reconnection starts standing at the normal spawn.

Every world entity includes `pose:null` while standing or
`pose:{kind:"sit",target_id:"<seat ID>"}` while sitting, including snapshots,
interest additions and updates without appearance. Stationary pose changes are
published at the normal snapshot cadence. Replace the previous pose with the
received value; `null` clears it. Old clients may ignore this additive field.
Mission message shapes are unchanged. Failed valid intents keep the socket open
and return `not_joined`, `invalid_input` (unknown target), `not_near_furniture`
or `seat_occupied`. Malformed intents follow the existing strict-frame policy.


## Jumping (additive version 1)

```json
{"version":1,"type":"input","seq":1,"move":{"x":0,"z":0},"jump":true}
```

The existing input envelope accepts one optional boolean `jump`. Omission or
`false` releases the jump intent; `null`, numeric/string values and client-supplied
height, velocity or position are rejected. Movement and jump share the increasing
`seq` and input budget. A false-to-true press launches only a grounded character.
Held intent cannot relaunch on landing, and airborne presses cannot boost velocity.
Browser/native controls send a one-tick press, followed by ordinary movement input.

Each world zone and mission `zone` publishes content-defined `jump:{speed,gravity}`
in meters per second and meters per second squared. Omitted/all-zero configuration
disables jumping. Enabled content must have finite positive speed/gravity, speed
at most 20, gravity between 1 and 100, maximum height at most 2 m and duration at
most 2 s. Shipped content uses speed 6 and gravity 20: a 0.9 m apex after 0.3 s,
landing after approximately 0.6 s. Private houses inherit their public zone's
configuration. Gravity advances at the existing fixed 20 Hz even when input
expires or a mission participant disconnects; clients never supply vertical state.

World entities always include `flight:{height,velocity}` and world snapshot/delta
messages include owner-only `self_flight` alongside `self_position`. Explicit
zero height/velocity publishes landing, including appearance-free cached updates.
Mission snapshots include the recipient's `flight`, and each partner/group
participant includes their own `flight`. Legacy readers may ignore these fields.
Clients reconcile local flight from acknowledged server state and replay pending
inputs; remote clients interpolate the published heights and freeze stale samples.

Horizontal positions remain ground anchors and use existing bounds, speed,
collision and objective checks. Jumping does not bypass walls or furniture or
create new elevated walkable surfaces. Jumping releases an occupied seat; seating
requires being grounded. World/house transfers and fresh joins reset flight.
Mission lobby, briefing, terminal and downed states reject jump input through the
same movement admission checks as walking. Jumping grants no inventory or reward.

## Outrider practice weapons (additive version 1)

Practice combat is available to an authenticated, joined, standing character in
a public zone with `training` content. It is disabled inside private homes and
mission instances. Existing movement and mission frames retain their contract.

```json
{"version":1,"type":"combat","combat":{"action":"fire","yaw":0,"pitch":0}}
{"version":1,"type":"combat","combat":{"action":"reload"}}
{"version":1,"type":"combat","combat":{"action":"switch","weapon":"p9"}}
```

`yaw` and `pitch` are radians: yaw zero points toward negative Z; positive pitch
points upward. Finite yaw is bounded to ±2π and pitch to ±π/2. Fire may omit zero
angles. Reload accepts only `action`; switch requires an authored weapon ID.
Unknown fields, null fields, duplicate JSON keys and client positions, damage,
ammunition, hits or rewards are rejected. Fire has no sequence field: cadence
and ammunition are checked on the world owner against server time.

```json
{"version":1,"type":"combat","tick":0,"last_seq":0,"combat":{"weapon":"ar4","ammo":29,"shots":1,"score":25,"hit":"bravo","reload_ms":0}}
```

Only the acting connection receives this ephemeral state. The server uses its
player position and jump height as the muzzle origin, intersects the nearest
authored target, and tests the ray against authoritative horizontal collision
parts, including rotated boxes, round objects and door gaps. A fire request does
not claim a target or hit. Blocked/cooldown/empty-magazine requests return state
without shooting. Firing never waits on sprint-to-fire recovery: a shot from
`sprint`/`tactical` lands immediately, drops the mover to `run` and arms
`fire_recovery`, which only delays re-entering sprint speed. Reload refills the selected magazine only after its server
deadline, observed on the next action. Switching has a 300 ms delay and cannot
bypass a reload. Score is practice-only; it awards no XP, coins, items or mission
progress. Sessions are per zone membership and reset on reconnect/transfer.

## Tactical movement (additive version 1)

Godot native and Three.js browser use the same Go simulation. An `input` may add
`movement`, alongside the existing optional `jump`:

```json
{"version":1,"type":"input","seq":42,"move":{"x":0,"z":-1},"movement":{"stance":"sprint","aim":false}}
```

`movement.stance` is required and one of `run`, `walk`, `sprint`, `tactical`,
`crouch`, `prone`. Optional `aim` is a boolean. Optional `dodge` must contain exactly
finite `x`,`z` components within [-1,1] with magnitude at least 0.1. Clients
transform directions through their camera heading; Go normalizes diagonals and
dodge direction. Unknown/duplicate/null fields and client state such as speed,
position, stamina, cooldown or duration are rejected. Tactical requests are
accepted only in zones whose content enables movement tuning. Missing `movement`
retains legacy input behavior, allowing existing clients/bots to connect.

Prone cannot be entered while airborne but is retained through a fall that starts
prone. Standing up arms `stance_recovery` (seconds, authored as `prone_recovery`),
during which `sprint`/`tactical` requests are served as `run`. Prone is slower
than crouch and keeps its own `mode` while aiming, firing or standing still.

Snapshots/deltas add `self_movement`; entities add `movement`. Mission snapshots
and participants add `movement`. State fields are `mode`, `velocity:{x,z}`,
`stamina`, `remaining`, `dodge_cooldown`, `slide_cooldown`, `stance_recovery`,
`crouch_held` and
`exhausted`. Durations are seconds. `mode` is idle/run/walk/sprint/tactical/crouch/
aim/slide/dodge/prone (legacy may appear when an old client is moving). State is
server-owned and disposable; it does not change inventory/reward persistence.

One fixed-step Go locomotion system validates all world and mission requests.
A dodge is consumed once at the next tick, retained through later held packets
and limited by grounded state, stamina and cooldown. Stance changes do not
advance physics per message. Input expiry cancels movement. Existing `last_seq`
acknowledgments and 20 Hz input/5 Hz publication are retained. Clients reconcile
movement state before replaying unacknowledged inputs. Content tuning and platform
controls are detailed in [tactical-movement.md](tactical-movement.md).

Legacy movement above the authored run speed also consumes sprint stamina and
falls back to run on exhaustion. Omitting the new intent cannot bypass stamina.

## Window vaulting and obstacle mantling (additive version 1)

Send `{"version":1,"type":"traverse","target_id":"cafe:window:2:0"}` or an authored obstacle ID such as `traversal_platform`. The authenticated public-zone subscription supplies identity. No endpoint, speed, height, duration, reward or position is accepted. Private homes and missions have no traversal targets in this stage.

Building windows declare `traversable`, `open`, `sill_height`, and local `inside_landing` / `outside_landing` X/Z points. Width and opening height come from `size`. IDs are `<building>:window:<index>:0` for outside-to-inside and `:1` for the reverse. Only open marked windows with sill 0.6–1.2 m and width at least max(0.8 m, twice the configured player radius) are admitted. Obstacle `mantle` metadata supplies height, depth, approach, landing and landing height. Existing content metadata publishes these fields to both clients.

The server checks grounded state, cooldown, facing toward the landing, distance <=1.6 m from the route midpoint, approach alignment and capsule/path/standing-landing clearance. Invalid targets return the existing `invalid_input` or proximity error; the player stays in place. An accepted request starts an immutable 20 Hz path: lift, cross, lower; vault lasts 0.9 s and mantle 0.7 s. It never changes position on receipt. Input messages during the action only advance their sequence acknowledgment; movement, jumping and dodging are ignored until completion and fresh input.

Owner and nearby observer deltas publish position, `flight` and `movement` on every traversal tick, including the landing tick; other world movement retains its configured snapshot cadence. Entity `pose` is `{ "kind":"vault"|"mantle", "target_id":"..." }` during traversal and null after landing. `movement.traversal` contains `route_id`, `elapsed`, authoritative `from`, and `returning`; `movement.traversal_cooldown` prevents repeated action spam. `flight.ground` (optional, default zero) retains a crate-top landing; jump heights are absolute above the zone floor. Disconnect removes membership; authorized zone transfers clear the action, pose and height. Published geometry is immutable. If an active path is blocked, the action reverses gradually along its checked path instead of teleporting to its start.

### Version 1 additive practice gunsmith messages (2026-11-21)

`gunsmith` accepts exactly `version`, `type`, `gunsmith`. The inner object is
strict and carries no player identity, stats, ammo, damage, position or rewards:

```json
{"version":1,"type":"gunsmith","gunsmith":{"action":"configure","loadout":{"weapon":"sr7","optic":"scope8","muzzle":"suppressor"}}}
{"version":1,"type":"gunsmith","gunsmith":{"action":"save","preset_id":2,"name":"Range sniper","loadout":{"weapon":"sr7","optic":"scope8"}}}
{"version":1,"type":"gunsmith","gunsmith":{"action":"load","preset_id":2}}
{"version":1,"type":"gunsmith","gunsmith":{"action":"list"}}
```

`loadout` allows only `weapon` (required), `optic`, `muzzle`, `grip` catalog IDs.
Empty part IDs mean none. Server content defines compatibility, visible shape,
magnification and handling multipliers. Configure/load require an active town
range membership, reject reload/switch busy states and retain existing ammo and
shot cadence. Save/list are private owner-scoped operations; slots are 1–5, names
are at most 40 UTF-8 bytes, and saved builds persist in PostgreSQL. Loading
revalidates current content. Missions reject gunsmith operations.

The private `gunsmith` response includes `action` and `gunsmith.presets`, each
with `preset_id`, `name`, and `loadout`. Equip additionally sends the existing
private `combat` response with new additive `loadout`, `magnification`, `recoil`
and `range` fields. Existing weapon switch inputs equip an unmodified build.
Only the public `equipment` selection is added to entity snapshots/deltas;
ammo, score, shots and saved presets remain private. Equipment is compared in
the publication/cache path, so stationary observers receive attachment changes.
Version stays 1 because these server fields and the command are additive.

### Version 1 airborne grips and authoritative ballistics (2026-11-22)

Input optionally includes `view:{yaw,pitch}` (finite radians, ±2π yaw and ±π/2
pitch). Tactical intent adds held `fire` and `grab` booleans. Movement remains
normalized intent, with fixed-step acceleration, stamina and sprint-to-fire
recovery. Entity `aim` replicates facing independently of strafing velocity.
Holding jump near an authored reachable ledge requests a grip. Go validates
height, facing, body clearance and stamina; `movement.ledge` publishes ID,
position, landing, left/right world hand contacts, heights and remaining time.
A fresh jump edge climbs; crouch drops. Timeout/stamina releases the grip.
`pose.kind` adds `hang`/`climb`; a climb's server-created route is carried in
`movement.traversal.climb_route`. It is never accepted from a client.

Combat adds `release`, `mode` with `fire_mode:"semi"|"auto"`, `deploy`, and
`leave` actions. Modes must belong to the equipped weapon's content definition.
Semi fire requires release before another accepted shot. Deploy enters the
content-defined live-fire arena; only deployed, living players within its bounds
can damage each other. Death blocks actions and movement until the server's
respawn deadline, including early redeploy. Town practice and existing missions
retain their separate behavior. Native/browser controls must send these actions;
clients never submit hits, material damage, destruction or HP.

An accepted shot broadcasts `type:"shot",shot:{shooter,weapon,sequence,origin,
direction,impacts,surfaces}` to zone subscribers. Each impact includes object ID,
material, world position/normal, remaining damage, penetration status and optional
victim/hit zone. Actual 3D entry/exit thickness and weapon power determine glass,
wood and metal penetration; concrete and unknown materials stop rounds. Public
entity `health` includes HP, maximum, active/dead, protection and respawn timestamps.
Private combat state adds hit_zone, damage, kills, fire_mode and ready_ms.

Snapshots include `surfaces` destruction records with ID, health, maximum, hits,
broken flag and at most four crack contacts. Shot events include changed records.
Window IDs are `<building>:window:<index>`; breaking glass opens its collision
volume and any authored safe vault route. Ordinary movement still collides with
the physical sill/frame. Destruction survives reconnects in the running zone;
it is ephemeral across gateway restart. Existing PostgreSQL loadouts are intact.

### Arsenal and handling continuation (2026-11-22)

Public entity `handling` carries `aim`, `fire_until` and `reload_until` timestamps
for accepted actions. Native/browser upper-body presentation uses them while
locomotion remains independently animated. Corrective same-player snapshots keep
input sequences monotonic. Dead players cannot send movement or traversal; firing
ends spawn protection, protected hits report zero damage, and redeploy cannot
refill an already active combatant's health.

Loadouts add optional `barrel`, `stock`, `magazine`, `ammunition` IDs. Existing
saved loadout JSON remains valid. Go resolves all parts from compatible catalog
entries; effective magazine size, damage and penetration are bounded. Private
combat state adds `capacity` and `reserve`. New weapons use finite reserves;
reloads transfer ammunition on server ticks, including when no fire input follows.
Changing magazine size conserves ammunition and cannot bypass reload/switch busy
states. Zero-reserve legacy content retains its prior unlimited practice behavior.
Cadence follows the weapon that actually fired; changing weapons cannot erase
that deadline or impose the new weapon's unfired cadence on the previous shot.

### Shotgun patterns (v1 compatible extension, 2026-11-23)

Accepted `shot` events may include `rays`, an array of at most twelve normalized
server-derived directions. `direction` remains the central ray; `impacts` contains
all accepted pellet contacts. Authored `pellets` / `pellet_spread` divide one
cartridge's damage among the rays. One cartridge consumes one round and advances
`shots` once. Clients never submit rays, spread, damage, seeds or hit declarations.
The private `combat.damage` feedback sums accepted target/player damage.

### Combat mission snapshots (v1 compatible extension, 2026-11-23)

A combat mission's private `mission` snapshot includes `combat` (the owned
weapon session), `health`, `enemies` (server-owned entities with `kind: guard`)
and a bounded recent `shots` list. Clients deduplicate shots by shooter/sequence.
`zone.training` defines the catalog/rules and `zone.colliders` defines cover.
The existing `combat` input is routed to the authenticated active mission lease;
only fire/release/reload/switch/mode are accepted. Elimination steps declare
`targets` and complete only from server-observed enemy deaths. Extraction uses
the existing position/graph validation and transactional reward receipt.

After the lobby snapshot, combat `zone.training` and `zone.colliders` are omitted
from repeated mission messages. Resolve them from the immutable content/board
definition by `mission_id`, including reconnects, and merge dynamic zone fields.
Native receive buffering is bounded at 1 MiB / 128 queued packets to tolerate
initial shader/model loading; input and health validation remain server-owned.

### Team Deathmatch matches (v1 compatible extension, 2026-12-13)

Zones may author `match` content (`mode:"tdm"`, `score_limit`,
`countdown_seconds`, `time_limit_seconds`, `min_players`, `max_players`,
optional per-team `team_spawns`). The server owns the full lifecycle:
`waiting` → `countdown` → `live` → `complete` → `waiting`. Deploying into a
match zone assigns a stable balanced team (`alpha`/`bravo`), spawns the player
on their team's authored spawns and starts the countdown once `min_players` are
deployed. Leaving or disconnecting keeps the scoreboard row but clears the
deployed flag.

Two additive server messages carry the state; clients never submit scores,
teams or results:

- `type:"match"` — `{mode, phase, score_limit, scores:{alpha,bravo},
  time_remaining_ms, countdown_ms?, winner?, players:[{id,name,team,kills,
  deaths,deployed}]}`. Sent inside the zone `snapshot`, on every phase change,
  participant change and counted kill, and once per second while `countdown` or
  `live` runs. Players sort by kills then ID.
- `type:"killfeed"` — `{seq, killer, killer_name, victim, victim_name, team,
  weapon, headshot?, scores}` broadcast for each elimination counted while
  `live`. `seq` is monotonic for the zone's lifetime; clients render entries
  with `seq` greater than the last seen.

Friendly fire between assigned teammates is suppressed server-side (zero-damage
impacts). Score-limit or time-limit completion sets `winner` to the leading team
or `"draw"`; kills after `complete` never change scores. After
`countdown_seconds` the match resets scores and restarts if players remain
deployed. Existing practice-range behavior is unchanged in zones without match
content.
