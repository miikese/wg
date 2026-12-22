# Architecture decisions

## Phase 11b — Locally embedded WebGL world

- Replace the world projection with the existing vendored Three.js 0.160.1 module;
  all requests remain same-origin, with no installation or downloads. The minimap
  remains Canvas 2D and names use literal DOM labels above the scene.
- Use a following perspective camera with drag orbit and scroll zoom. Movement
  rotates keyboard direction into world space before the existing input-only
  protocol; the orthographic top-down view keeps north up.
- Derive world facing in the simulation from accepted nonzero directions and
  retain it on stop/expiry. Add server-only yaw to version 1 entities and include
  it in cached JSON/interest change detection. Interpolate remote position/yaw
  100 ms behind receipt time, using the shortest angular arc and freezing stale
  samples. Mission facing uses its existing authoritative position observations.
- Share geometry/materials and reuse avatars/markers between frames. Dispose
  graphics resources and event listeners on logout/re-entry. Medium caps pixel
  ratio at 1.5 and uses two lamp lights, Low at 1 with no lamps, High at 2 with
  four lamps and a single 1024px shadow map. Server content defines scenery and
  gameplay bounds; buildings remain decorative.

## Phase 11 — Embedded browser playtest and per-tab authentication

- Keep the Godot client and authoritative simulation intact. Serve `/play` as
  embedded plain HTML/CSS/ES modules with Canvas 2D. Project cuboid geometry into
  an isometric 3D view in JavaScript and retain a top-down toggle; this gives depth
  without a graphics dependency, CDN, downloaded assets or WebGL requirement.
  Outfit asset keys deterministically select placeholder colours and slot shapes.
- Browser WebSockets offer `mission.v1` followed by `bearer.<access JWT>` in the
  subprotocol header. Validate the existing access token and same-origin host;
  select only the public protocol so the token is never echoed. Reject ambiguous
  auth, foreign/missing browser origins, extra protocols and all query credentials.
  Headers avoid URL credentials, and per-tab in-memory tokens allow two accounts
  without cookie collisions. Existing native header clients remain compatible.
- Expose access-protected immutable configured world/decoration/mission metadata
  at `/api/v1/play/content`. The filtered mission board alone drives offered
  admission; cached graphs support retained night-group reconnects after dawn.
  House layouts and owned wardrobe state come from existing private messages.
  `BROWSER_HUB_CONTENT_PATH` selects JSON decoration independently of gameplay.
- Prediction is approximate because acknowledgments describe held directions,
  not separate displacements. Bound it to eight fixed steps and one second of
  fresh feedback, always applying authoritative correction. Transfers clear
  pending directions while retaining the highest sent sequence to avoid reusing
  an in-flight input. Remote interpolation freezes stale observations. Losing
  focus sends stop intent; server input expiry also stops background tabs.
- At a confirmed terminal mission result, suppress only expected stale-command
  errors within 500ms of that result (including a reply immediately preceding it).
  Other gameplay errors remain visible. Registration switches to login after
  account creation so a subsequent throttled login can be retried correctly.
- Add Go served-asset/authentication/real-socket checks and dependency-free Node
  model/syntax tests. Real UI acceptance uses Chrome's built-in DevTools protocol
  from Node's native WebSocket, with no browser-driver package or downloads.
  Browser automation is optional for development; screenshots/reports stay in
  gitignored `.devdata`. Only this session edits the repo. Normal `.git` remains
  read-only; conventional milestones are saved in `/tmp/project-mission-phase11.git`
  and a complete `.devdata/phase11-commits.bundle` descending from Phase 10.

## ADR-013: Private homes, invitations, and wardrobe authorization

**Status:** accepted — 2026-11-17

Each authenticated player receives one durable home, lazily provisioned for existing accounts from the starter layout in `content/houses/*.json`. Home identity is the player UUID; character identity is derived from account storage. The single world loop owns interior instances, proximity checks, invitations, occupancy, and transfers. Layouts declare exterior door, interior bounds/spawn/exit, mirror, speed, and asset key. The shared apartment entrance selects the authenticated player’s private instance or an explicitly invited home.

At most eight guests may occupy a home, plus its owner. Invitations target online character IDs, expire after five minutes, and are consumed on entry. Owners can invite/kick from any joined location. Owner disconnect/leave revokes invitations and returns guests to their saved exterior position; guests may remain while the owner exits the interior. Empty interiors are reclaimed. Exterior capacity counts reserved return slots so exits and kicks cannot strand occupants. Transfer preserves the socket and sequence, clears movement and old queued zone frames, and sends a fresh snapshot/clock.

Equip, unequip, and load-preset requests must be admitted by the world at a house mirror or a content-defined clothing-store circle. Inventory listing and saving the current outfit do not change appearance. Admission uses current authoritative position and membership; an admitted operation may finish if a subsequent kick changes location. Ownership validation remains transactional in the wardrobe service. The Phase 8 friend graph is deferred; Phase 4 explicitly grants access by authenticated owner invitation to an online player, without implementing social systems. Invitations and occupancy are ephemeral; ownership and outfits survive restarts.

## ADR-012: Persistent player wardrobe and versioned appearance

**Status:** accepted — 2026-11-17

Wardrobes belong to authenticated players. Inventory references stable catalog IDs, equipment references both owned inventory and the catalog slot, and player row locks serialize transactions. Presets numbered 1–5 snapshot the current server outfit and revalidate ownership on load. A full skin occupies the whole outfit; equipping one clears other slots, while equipping any slot clothing removes the full skin. Repeating an unchanged operation leaves `appearance_version` unchanged.

The gateway validates and upserts `content/items.json` at startup. Item IDs, slots, and asset keys remain stable; existing inventory is preserved. Five content-declared shop starter clothes are granted lazily to existing/new accounts. Remaining items declare mission, shop, or event unlock sources; a server-only idempotent grant hook enforces those sources. No client message grants items. Mission/shop/event mechanics and house/store location restrictions belong to their later phases.

The five wardrobe operations use the existing authenticated WebSocket. Mutations require a joined socket; the unique membership and serialized socket session order its requests. Join holds the player row lock through membership creation so a concurrent outfit commit cannot make the initial snapshot stale. Committed updates follow the trusted character identity across a concurrent leave/rejoin and ignore older versions. If the join transaction fails after creating membership, the handler removes it. Initial/spawn entities include asset keys for the full outfit; movement updates carry the version and resend appearance only when it changes. Saved presets and inventory remain private to their owner.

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

## ADR-010: Stable load acceptance reports cadence as a machine limitation

**Status:** accepted — 2026-11-17

The Phase 2 load runs on a two-core Intel Celeron N4020 with the gateway, bot clients, embedded PostgreSQL, and Redis on the same machine. A sequential 12-second integration run kept 100 sockets alive, acknowledged every bot, and measured maximum world clock skew of 0.876 ms, but delivered only 35–40 delta updates per bot against the declared 5 Hz. Cadence below 75% is a warning metric rather than a failure; no further performance tuning is authorized for this machine. Acceptance requires no disconnects, acknowledgment of every bot, periodic world-time observations, and maximum clock skew ≤2 ms. Protocol and I/O errors still fail the run. The bot prints the declared rate, update-count range, minimum cadence percentage, and any WARNING in its JSON report and logs.

The required isolated 60-second, 100-bot live run is recorded in `docs/progress.md`. Run it once with no lint, compilation, or other tests competing during the measured interval. Snapshot/delta counts exclude the initial join snapshot and provisioning interval. On stronger hardware, increase the content-defined `snapshot_hz` from 5 to 10 or 20 and restart; valid rates are the positive divisors of 20. Operators may select a different content file with `WORLD_CONTENT_PATH`. Movement authority stays at 20 Hz regardless of publication rate.

The fixed one-second WebSocket input window rejected a legitimate bot when the loaded machine delivered buffered 20 Hz input frames in a burst. The input limiter now uses a per-connection token bucket with 60 frames/second replenishment and a bounded 120-frame burst. Unit checks cover sustained limits, bounded idle allowance, normal 20 Hz input, and delayed delivery; movement remains fixed-step and extra inputs cannot increase speed. This fixes a stability failure without loosening movement authority or tuning publication cadence.

## ADR-011: Development inspection uses a read-only simulation-owned snapshot

**Status:** accepted — 2026-11-17

`GET /debug/world` serves a self-contained dark canvas viewer and polls `GET /debug/world/state` twice a second without overlapping requests. The simulation goroutine copies the current tick, server clock, content-defined zone bounds/cadence, and every joined character's public ID, name, and position, bypassing gameplay interest filtering solely for inspection. The HTTP goroutine serializes that copy; it never reads mutable simulation maps directly, creates a membership, accepts inputs, or reveals account emails, credentials, or tokens. The page draws all zones, follows each group's positions, and interpolates the sky marker between server observations. Names are drawn with canvas text, never inserted as HTML.

The gateway registers both routes only for the exact `APP_ENV=development` value; production and other environments return 404. The launcher link appears only in development. Responses are not cached, the page has no external resources, and its content security policy restricts network requests to its own origin and disallows framing. This deliberately simple local development feed has no authentication and belongs on a development gateway; production does not register it.

## ADR-014: Mission authority, frozen graphs, and durable reward receipts

**Status:** accepted — 2026-11-17

Mission JSON declares a validated acyclic graph of reach/interact steps, dependencies and eligible roles, level/time admission, geometry/speed, guaranteed item drops, and bounded lifecycle/failure timers. Phase 5 executes solo missions; partner/group schema cardinalities are validated while admission rejects their unimplemented gameplay. Level is read from the owned database character and time comes from the existing world clock. Each private mission goroutine owns movement, objectives, lifecycle, and its 20 Hz tick. Inputs are directions and interaction intent; clients never declare positions, objective completion, or rewards.

A run persists a frozen definition. Success locks the run and player, reads those frozen rewards, and commits character stats, inventory, a unique receipt, and success in one transaction. Repeated settlement returns the durable receipt. Guaranteed drops are validated against the item catalog's mission source both at startup and at settlement. XP accumulates without changing level because no leveling curve exists in this phase. Run history/receipts remain after ephemeral instance cleanup. Unfinished runs fail on process restart; in-process socket reconnect uses a bounded grace period. One gateway owns this instance manager; cross-process failover is deferred.

## Phase 6 — Partner admission and rewards

- Night Delivery uses two ordered content roles in a shared private 20 Hz instance. Targeted invitations use the friend's known character ID; acceptance checks the authenticated recipient. The persistent friendship graph belongs to Phase 8 and is not introduced here. Invitations and FIFO auto-match entries reserve one active run per player and expire into an NPC fallback after the content's fixed 30-second wait. Night/level admission is rechecked when pairing and entering briefing; a run admitted at night may finish after dawn.
- Each human keeps the existing per-player run and unique reward receipt, linked by a mission team. Team settlement locks the team and grants all human rewards in one transaction. NPCs have no accounts or receipts. The earned teamwork bonus is persisted with settlement and stays fixed across retries/restarts.
- Objectives declare live support checkpoints, joint proximity, and security traps that down the completing participant. Revival uses server positions; the shared downed timer fails the whole team. Pings expose the sender's server position for five seconds with one marker per human and a one-second cooldown.

## Phase 7 — Group rosters, power synchronization, and contribution receipts

- Operation Blackout lobbies request an exact roster size from 8 through 20. Join order assigns groups of four and the ordered Hacker, Medic, Scout, Breacher roles; the final squad may be partial. Every participant must connect and become ready. Join and briefing recheck the owned level and server night. A night-admitted operation may finish after dawn. Shared lobby IDs admit players; inputs thereafter use only their authenticated connection lease.
- Four distinct district circles require the entire roster split as evenly as possible: `floor(players/4)` per district, with the remainder assigned to the first districts. All four must hold continuously and simultaneously; any missing occupant resets hold progress and uncommitted hold scores. Hold duration is `hold_ms + (players-min_players)*hold_ms_per_extra_player`. Each vault interaction requires `floor(players/4)` different players of its content role. All players must individually reach extraction. Geometry, graph, timers, and scoring constants live in JSON.
- Successful district ticks and unique role/extraction actions earn server contribution points. Per-player XP/coins equal frozen base rewards plus `min(contribution,score_cap)` times the content point rates. Settlement locks the group, then players in stable order, and atomically freezes scores, all inventory/stats, unique receipts, and success. Retries return original receipts even if a new score map differs. Unfinished operations fail on restart; no social systems are introduced.
- Group wire snapshots send objective IDs/state/counts; the authenticated board supplies immutable graph metadata once. This avoids repeated graph serialization and decoding for every participant while retaining authoritative positions, roles, progress, and rewards. Group bots use the board graph and bound outstanding directions to four on their 20 Hz timer, preventing delayed feedback from accumulating obsolete movement. Earlier solo/partner snapshot formats remain intact.
- Production performance acceptance uses normal builds on the two-CPU budget. Race-instrumented bot integration retains every gameplay, connection, and durable reward assertion, but records cadence/work without enforcing production timing thresholds; race instrumentation substantially changes CPU cost and scheduling. The CLI and normal bot tests always enforce the original 19 Hz minimum and 50 ms maximum work budget.
- Group release and pending commands may interleave across participant sockets. After all humans have observed committed success, bots drain expected stale-command rejections until each socket receives the same group's cleanup. During gameplay, missing membership still fails acceptance; cleanup cannot replace success, rewards, or connection checks.


## Phase 8 — Durable social authority and live communication

- UUIDs are canonicalized to lowercase before identity checks and Redis keys, preventing self-kick and scope mismatches from differently cased input. Social targets use public player UUIDs; character UUIDs remain world/mission identities. The authenticated socket supplies the actor. Parties persist across disconnects and contain at most four players; a departing leader transfers to the oldest remaining member. Families allow one membership per player and boss/captain/member ranks. Captains invite and remove members; bosses manage captains and transfer leadership. A boss must transfer or disband before leaving. Disband requires an empty vault. Family bases expose a content asset key until a later phase implements gameplay there.
- Short PostgreSQL social transactions use one advisory graph lock, then the existing player/character lock order for vault changes. This deliberately simple single-world-gateway design serializes capacity, rank, invite, and block changes without cross-group deadlocks. Social requests have bounded Redis limits; larger-scale graph partitioning is future work. Coins move atomically between the owned character and family vault with a ledger; client UUID retry keys are unique per player while the family exists. Changed amounts/families for a live key are rejected. Deposits allow any member; withdrawals require boss/captain. The leaderboard ranks current member XP sums, then family name/ID, and exposes no balances or member identities.
- Presence uses a Redis sorted set of expiring socket leases, renewed periodically. Closing one socket removes only its lease; crashes age out. Presence is advisory, and a Redis lookup error after a committed mutation must not induce a vault retry. Chat uses private Redis Pub/Sub inboxes and does not persist history or offline whispers. Every send checks channel membership, blocks, and mutes; transport delivery checks them again. The simulation supplies zone recipients, including private house isolation. Profanity filtering is an injectable fail-closed hook; the default whole-word masker reads its vocabulary from JSON (initially empty, so operators supply their vocabulary). Reports store private moderation reasons without automated penalties.

## Phase 9 — Native Godot client

- Target Godot 4.3+ desktop with the compatibility renderer and placeholder primitives. The existing protocol requires bearer upgrade headers, which native WebSocketPeer supports; browser authentication remains outside this phase. No protocol messages change.
- Keep passwords and tokens in memory. Serialize HTTP requests and refresh rotation, discard an uncertain refresh result, and reconnect with new headers before expiry. On reconnect, wait briefly for the server's automatic mission resume before joining the hub within its five-second deadline.

- Bundle byte-identical world/item/house JSON copies under `client/data` for native exports; `client/tools/sync_content.py --check` prevents drift. Hub decoration is declared separately in `content/client_hub.json`; primitives are visual and movement collision remains the server's current bounds model. Mission geometry comes from authenticated board/state responses.
- Predict one fixed 50ms normalized direction step per sent input, discard acknowledged intent, and replay at most 32 pending steps over each server position. The protocol acknowledges the latest held direction rather than a discrete displacement, so prediction is approximate under jitter; the server correction always wins. Transfers discard pending steps and preserve world sequences, new memberships/runs reset them, and remote samples interpolate with a 250ms delay and freeze when stale.

- Cache data-driven mission graphs in the client bundle for fresh reconnects after dawn, when the filtered board no longer exposes a running night mission. Authenticated board definitions overwrite the local copy, and all admission/progress/rewards remain server-owned.
- Render chat using TextEdit, preserve markup as literal text, bound local history to 200 lines, and validate social UUIDs/clean input controls before encoding strict frames. Friends/parties poll while their panel is open, within the shared social budget.

- Keep server tests independent of an installed graphics engine. Add explicit client test/live/lint Make targets and a client CI job with SHA-256-pinned Godot 4.3 plus gdtoolkit 4.3.3. Graphical acceptance uses two independent main-scene processes and public-ID coordination files; no test token files are created. Owned gateway/process cleanup runs even when checks fail.
- Use a blue ambient night fill so low-poly characters remain readable while the server clock still drives sun, sky, and window emission. Generated client content is checked for obsolete files as well as byte-for-byte matching sources.
## Phase 10 — Admission boundaries and unambiguous intent

- Preserve the existing fixed-tick authority and version-one message shapes. Reject
  JSON duplicate/escaped-duplicate keys, null values, differently cased field names,
  invalid UTF-8 and excessive nesting before ordinary typed decoding. This removes
  encoding/json's last-field-wins and case-insensitive ambiguities for client intent.
- All versioned HTTP routes share a Redis per-IP budget, including unauthenticated
  upgrade attempts and account/board reads, in addition to existing auth/social
  limits. Bound authenticated socket reservations globally and per player before
  database work, releasing them on every exit; allow two overlapping sockets for
  short reconnects while simulation leases still prevent duplicate characters.
- Production uses one loopback gateway behind Caddy. Trust only explicitly configured
  direct proxy CIDRs and require Caddy to overwrite a single X-Forwarded-For IP.
  Chains are rejected; untrusted forwarding is ignored. No arbitrary public proxy
  lists, client-supplied forwarding chain, or general browser CORS is enabled.

- Current govulncheck found five reachable advisories in the previous pgx, go-redis,
  x/text and newly added compression versions. Pin pgx 5.9.2, go-redis 9.7.3,
  x/text 0.41.0 and compress 1.20.2. These patches require a newer Go baseline;
  use Go 1.26 with supported patch toolchain 1.26.11 in module/build/CI, Alpine
  3.24 in the runtime image, and checksum-verified golangci-lint 2.15.0 with its
  migrated version-two config. Preserve enabled quality rules and add the pinned
  govulncheck 1.1.4 CI check. Prior cached results are not final verification for
  these dependency/toolchain changes.

- The v2 lint migration preserves default correctness and revive rules. Disable
  newly introduced QuickFix/builtin-renaming style suggestions, and scope gosec
  false-positive exclusions to the existing public embedded-development URL, one
  temporary content fixture, and the listener-assigned test port conversion.
  No production security check is disabled globally and unrelated phase files
  are preserved.

- Build the pinned versioned govulncheck command with `GOTOOLCHAIN` taken from
  the repository's `go env GOVERSION`. Versioned `go run` may otherwise use an
  older system compiler despite the main module's toolchain selection, causing
  package-loading failures against current dependencies. This keeps local and CI
  scanners on the selected project compiler without changing scanner/dependency pins.

- Run CI race packages sequentially with a 30-minute package timeout, matching
  launch verification. The complete mission package takes 684.592 seconds under
  the detector on the two-CPU host, exceeding Go's default 10-minute deadline.
  Serial packages avoid competing embedded database fixtures and keep all
  correctness checks enabled; normal-build load tests retain their performance gates.

## Phase 11c — Original procedural characters

- Use shared low-segment primitive geometry, dark back-face shells and per-rig animation state. Named parts and seeded palette/blink timing preserve original silhouettes without downloaded art. Rendering stays under 6,000 triangles including outlines/effects.
- Copy public slot/rarity/asset-key metadata from content/items.json into web/play/catalog.js because remote appearance messages carry keys without rarity; owned inventory replies override that visual snapshot. Neither copy nor unknown-asset fallback grants inventory. Mythic is future visual metadata only.
- Locally vendor GLTFLoader and its geometry/skeleton utilities from the existing Three.js 0.160.1 package. Missing or invalid self-contained assets retain procedural art; valid full skins replace the body, with separate skeletons/mixers and shared immutable resources. Wave is local visual state, with no protocol change.
- A separate bounded WebGL preview shows only the confirmed outfit and is disposed on panel replacement/close/logout. User edit scope excludes README and backend/content changes, so instructions and art contract live in docs/art-spec.md.

## Phase 11d — Instanced city and server-clock sky

- Preserve authenticated building/tree/lamp/board metadata and live store/home circles. Derive bounded roads/sidewalks/crossings, roof variants, benches/crates/fences and parked cars deterministically around those existing hub placements. Decoration is visual only; server movement and interactions are unchanged.
- Instance opaque props and window/lamp/ring surfaces by shape/material, with per-instance colours. Window grids cap floors/rows/columns. Shared emission makes windows warm at night and lamps bright at dusk without per-prop lights. Low defaults to DPR 1 and a 30 FPS rendering cap with shadows disabled.
- Use a shader sky gradient, matching horizon fog, sun/moon geometry and 140 seeded star points from server fraction/phase. Hemisphere and directional intensity change continuously with daylight; houses retain their interior lighting. No external art, CDN, postprocessing or content edits are required.
- Keep existing projected billboard labels and exact E/M/H anchors. Public art fixtures and manual instructions live under web/play/tests and docs, within the requested edit scope.

## Browser mobile/controller/guest follow-up

- Preserve the completed Phase 11b–11d renderer, content anchors and server
  authority. Follow-up changes stay under browser play assets and documentation.
- Guest entry is one click with generated account credentials and character name
  through the documented account APIs. No backend auth files are in the allowed
  edit scope. Tokens remain tab-local in memory; reload/logout loses guest access.
  Existing account quotas apply and abandoned guest rows remain in PostgreSQL;
  recoverable guest accounts and cleanup require a separate backend phase.
- “Console” means standard browser Gamepad API support (Xbox/PlayStation-style
  controls), not native console certification or an installable console build.
- Phone controls use pointer capture for an independent left thumbstick and
  camera drag, with responsive safe-area layouts and Low rendering defaults.
  Standard browser gamepads use radial deadzones, edge-triggered actions and
  menu focus navigation. Resets require neutral controls before resuming.
- The home facade sits just behind its interaction anchor, so the following
  camera sees a player standing at the initial door rather than the back of an
  opaque door panel. The server door position/radius and visual ring stay exact.



### 2026-11-19 — Browser movement key tracking and camera framing

The automated keyboard-to-input regression reproduced two client defects: movement tracked printable `event.key`, so physical WASD keys could stop working under a different keyboard layout, and clicking into chat/inputs retained held movement keys, allowing an old W/S state to cancel later movement on the forward/back axis. Track and release movement by `event.code` (with a printable-key fallback when code is absent), clear keyboard/touch/controller intent on editable focus as well as blur and visibility changes, and share the normalized keyboard vector between input generation and tests. The existing camera-relative rotation sign, authoritative X/Z bounds and prediction/reconciliation passed the standard-key quarter-turn checks; no server or wire-message change was needed. Mouse and single-finger drags now share the controller orbit path and release pointer capture on blur. Third-person distance measures horizontal ground distance, defaults to 5 m behind/2.2 m above ground aimed at the 1 m chest target, and all zoom controls clamp to 3–12 m. The `~` FPS overlay reports held keys, the last successfully sent input vector, active camera yaw, prediction and a separately retained authoritative position. Chrome checks measure actual outgoing-input duration to distinguish delayed browser events from a movement-speed fault.


### 2026-11-19 — Phase 11e: shared authoritative collision

Renderer kinds constrain shapes at authoring validation: buildings/cars/crates/
fences use boxes; trees/lamps/benches use circles. Accepting the opposite shape
could produce invisible or invalid procedural art while retaining server blocking.
The two-tab smoke runner retains Medium as its default, accepts an explicit Low
preference for software WebGL, and records that preference with its result.

Resumed collision and two-tab functional acceptance, focused normal/race checks
and CI lint pass. Broad 20-player timing is still pending: both current code and
pre-collision `1ca4275` fail the unchanged timing gate on the saturated, swapping
host. Keep Phase 11e in progress, preserve the failed evidence and leave mission
code/performance thresholds unchanged. See `docs/phase11e-test.md` for results.

Solid hub geometry now lives in `content/world.json` as typed box/circle colliders with visual dimensions, yaw, colour and optional doorway recesses. The city reads those records directly; the former visual-only building/tree/lamp arrays and hardcoded car/bench/crate/fence placements were removed. Building/prop placements were moved off the shared roads and interaction approaches. Home/store/board anchors are non-solid rings and floating labels; their former opaque kiosk/portal boxes crossed reserved roads or the spawn and have been removed. Server content validation rejects blocked spawns, roads, store/board/home approaches, out-of-bounds geometry, malformed shapes and unusably narrow doors. This establishes one source for visible and blocking geometry before Phase 11f replaces selected solid footprints with room walls.

A static spatial grid per zone supplies a swept-circle solver, resolving X then Z in small steps. Rounded-box strips/corner caps and circle contacts are swept analytically; thin walls cannot be skipped by an endpoint test. Stable part ordering, radius 0.4 m, distance epsilon 1e-8, the same tangent tolerance and axis order are shared by Go and JS. Collision-enabled content limits speed to 40 m/s to bound per-tick work, while hub movement stays at 6 m/s. The browser owns its index in the world model and reuses it for prediction and acknowledgment replay. The 48-case checked-in fixture has fixed expected positions plus penetration/speed invariants in both languages. Private-house zones clear public colliders rather than copying hub geometry into their local coordinates. Player-versus-player collision is outside this phase.

Every world publication adds owner-only `self_position`, preserving version-one input and entity message shapes. This lets the load bot keep its lightweight metadata decoder while receiving reliable stationary-wall feedback, and lets prediction reconcile even when no entity changed. Bots reset their seeded wander direction after two seconds with less than 0.12 m of authoritative progress; their regular direction change is five seconds. The debug checkbox batches collider wireframes into one draw call and releases its graphics resources on transfer/logout. The focused world benchmark measured roughly 6.8 microseconds and 96 bytes per move on the two-core Celeron N4020; Chrome confirmed all four building sides, wall sliding, the door recess and agreement of settled predicted/server positions.


### 2026-11-19 — Phase 11f shared rooms

Resolve explicitly referenced building JSON beside the configured world file and publish the resolved metadata/colliders through the existing authenticated content response. Use full thin-wall collision at ground-level windows (their sills cannot be walked through), splitting only the 1.6 m door gap. Render door/window apertures separately from those horizontal collision boxes. Frames/glass, floor/ceiling, bounded lights, local roof/near-wall fade and a camera ray/room constraint use the same source. Keep doors physically passable and animate panels from nearby players, with no new access or transfer protocol. Move store/mission anchors into their actual rooms and remove the fence blocking the Garden Apartments approach.

Use a fixed four-point-light pool (two at Low), shared geometry and per-wall instancing. Preserve Low's DPR 1/30 FPS target, correcting RAF rounding and using elapsed time for short visual transitions at low frame rates. Software WebGL acceptance proves room behavior, not Celeron GPU performance; the hardware FPS target remains explicitly unverified. No prior-phase re-audit or unrelated runtime changes.

### 2026-11-19 — Phase 11g furniture and shared sitting

Keep the five public rooms in the hub. Each building references one strictly
validated interior JSON file; the loader derives solid boxes, the store mirror
circle and briefing-table circle from the same furniture metadata used for art.
All solid equipment blocks movement; rugs remain walkable. Shared apartment
lounges supply furniture and seating without granting private-home ownership or
wardrobe access. Wardrobe and mission rewards continue through existing services.

Use two minimal version-one furniture intents and an additive entity pose to
publish sitting through existing interest snapshots/deltas. The world command
loop reserves each authored seat atomically, checks current membership and
proximity, and clears reservations on movement or membership changes. Standing
publishes an explicit null pose so clients clear old seated animations. Poses
are immutable while queued; cached entity encoding includes pose state.

Keep the authoritative ground anchor in front of each solid seat, with enough
clearance for the movement circle. The renderer offsets the rig onto the cushion,
derives cushion height from the procedural silhouette, bends both knees, and
aims the seated camera above sofa backs. Furniture uses shared geometry and
instance batches (28 calls, 292 instances, 4,992 triangles for shipped content)
and adds no point lights. Optional full-body GLBs without a sit clip display the
procedural rig while sitting. Seat occupancy is session state and does not persist.

On entering a seat, choose an initial camera angle into the room when wall
retraction would leave less than 2.4 m of viewing distance. Prefer the view in
front of the character; keep an already roomy angle. This happens once per seat
entry so subsequent mouse/touch/controller orbit retains user control. The live
test additionally requires enough horizontal camera distance to show the seated
character and furniture; pose correctness alone does not establish usable framing.

Update the existing house gateway regression to navigate using loaded collision
and the current store mirror, replacing its obsolete outdoor-coordinate assumption.
Keep prior phase performance status separate; software WebGL does not establish
the hardware FPS target.


### 2026-11-19 — Shared authoritative jumping and native content continuation

Add optional boolean jump intent to the existing version-one sequenced input;
publish an explicit value-type flight state separately from the horizontal ground
anchor. One shared deterministic physics package serves public worlds, houses
and all mission types. Simulation applies takeoff on a grounded input edge and
integrates gravity once per tick, independent of subsequent input availability.
Repeated frames never add height; current collision/proximity/reward rules still
use authoritative horizontal anchors. Transfers reset vertical state, jumping
releases seats, and airborne seating is rejected. Elevated platforms, jumping
over props and per-room ceiling collision remain outside this flat-ground feature.

Use content-authored speed 6 m/s and gravity 20 m/s² (0.9 m apex, 0.6 s duration).
The browser and Godot predict/reconcile flight with existing acknowledged input
replay; remote rigs interpolate height. Keep the following camera aimed at the
ground anchor to show the arc without vertical camera bounce. Browser R3 preserves
existing A/Cross interaction and menu confirmation; phone Jump and keyboard Space
are one-press actions suppressed during typing, menus and focus loss. Touch Jump
fires on pointer press so a second finger can jump while the thumbstick retains
its pointer capture; compatibility clicks do not repeat the action.

Refreshing exported native content exposed the earlier city phase's stale hub
copies and removed decoration arrays. Include referenced building JSON in native
exports and derive native placeholder facade dimensions/window lighting from that
content. This restores the existing graphical checks while continuing to use the
browser's furnished-room renderer for the richer shared interiors.


### 2026-11-19 — Hardware acceptance and foreground tab behavior

The browser acceptance runner gives focus emulation to the active tab and disables
it for the observer; the observer remains connected and receives authoritative
state. This represents normal browser tab behavior and avoids measuring two
artificially foreground views on one GPU. Hardware checks use ANGLE/OpenGL and
record the unmasked renderer, page visibility and actual rendered-frame samples.
The Intel UHD Graphics 600 is available here through Mesa. Busy-host measurements
near 30 FPS remain evidence of observed performance rather than proof of the
sustained target. The original 20-player server timing thresholds remain unchanged;
the final two-thread normal test passes them with durable rewards and no disconnects.


### 2026-11-19 — Adaptive Low resolution and readable world labels

A controlled Intel UHD Graphics 600 probe measured 28.4 FPS at ratio 1 and
29.8 FPS at ratio 0.7, with median draw CPU cost falling from 7.7 ms to 5.5 ms
and the 95th percentile from 21.5 ms to 14.3 ms. Keep Low's 30 FPS cap and initial
ratio 1; reduce 3D resolution in 0.1 steps every two seconds when frames fall
below 28.5 FPS, bounded at 0.7. Restore 0.05 after ten seconds of stable frames.
Other quality presets retain their configured resolution. Background tabs and
long pauses reset the stability timer. HUD text remains at normal resolution.
This responds to rendering cost without changing gameplay inputs or simulation.

Use "You" and compact generated guest labels over avatars, and hide seat prompts
while the player is seated. The existing Stand prompt stays visible. This removes
the overlapping labels found in the final shared-sofa screenshot.

### Outrider upgrade (2026-11-20)

- Preserve Go/Godot/Three.js architecture and existing social, wardrobe and mission
  contracts; add original military art and a safe practice range incrementally.
- Keep movement strength as normalized intent below the server's configured cap.
  Sample modifiers independently of render FPS and allow release during prediction
  suspension. Pointer release belongs to its own input source.
- Practice combat is serialized on the world owner with bounded authored handling,
  exact horizontal obstruction, private ammo/score and no persistent rewards.
  Full PvE/PvP requires a separate authority, replication and mission design pass.
- Use reproducible self-contained original skinned GLBs shared by native/browser,
  under the existing 6,000-triangle character budget. Keep legacy owned skins and
  modular slots. Included clips do not imply implemented physical actions.
- Record hardware/export limitations explicitly; software-rendered browser counters
  are not phone performance acceptance. Detailed status is in shooter-upgrade.md.

- Native rendering batches authored obstacle geometry and provides camera-only
  physics shapes; authoritative player movement remains on the Go server.
- Imported animation libraries are cloned per native actor before enabling loop
  modes. Upper-body modifier tracks layer over locomotion; materials are cloned
  only for painted outfit slots, and cloned skeleton resources are released.

### Authoritative tactical movement (2026-11-20)

- Godot/GDScript remains primary, Three.js remains the browser client, Go remains
  authoritative. Native actors continue to interpolate Go positions; GDScript
  collision/locomotion is disposable prediction, not a second authority.
- Replace new-client speed strengths with stance requests and one Go integrator
  shared by hub, homes and all mission kinds. Optional version-one fields retain
  the existing Input API and old bot/client behavior without a data migration.
- Latch one dodge until the simulation consumes it: live testing showed that a
  subsequent held packet could otherwise overwrite an action before its tick.
- Q/G dodge and X directional evade preserve E interaction and F social. Do not
  claim low-ceiling crouch or vaulting without height-aware server collision.
- Native swept-circle prediction mirrors authored server obstacles rather than
  locally trusting CharacterBody3D positions. Vertical traversal is a separate
  geometry/authority phase, not a cosmetic animation toggle.

### Native presentation and build acceptance

- Preserve the six authoritative wardrobe slots; expose real owned items and
  existing presets instead of creating unused categories or mock inventory.
- Keep showroom rendering in a separate native SubViewport with bounded geometry;
  fit the full body and expose manual inspection instead of automatic spinning.
- Normalize nullable/legacy standing poses at native state ingestion. Connected
  graphical tests exercise the full input loop as well as disposable prediction.
- Enable platform texture imports required by Android exports. Export arm64 debug
  APKs with a local debug key and verify signatures; Windows exports remain unsigned.
  Build outputs, SDKs and signing keys stay outside Git.

### 2026-11-21 — Approved traversal paths

Continue the partial traversal implementation using a dedicated strict version-one `traverse` message. Authored local window landings and obstacle metadata generate the same target IDs in both clients. Horizontal walking retains solid window sills. Traversal checks full wall-aperture volumes and swept player radius along fixed lift/cross/lower segments, plus standing clearance at the landing; closed glass is solid. Routes are admitted using server position/facing and cannot carry client endpoints. Active poses publish at 20 Hz, and input remains acknowledged without modifying the action. Ground height supports crate-top landings and later jumps. Restrict this milestone to marked public hub geometry; slopes, arbitrary ledge detection and mission traversal remain outside this request. Verification is limited to world/protocol/launcher Go packages and relevant Node tests as instructed.

Traversal live acceptance exposed edge trapping when a raised landing lost floor
support before the player radius cleared the platform. Go and both predictions
now retain contact until the whole radius clears the edge; Go and Node regressions
cover walking off after a mantle. Preserve the existing development server while
using separate dependencies for connected browser acceptance.

### 2026-11-21: Resume licensed Warden and repair existing indices

Use the existing 11,836-triangle, 122-bone CC BY-SA 2.5 Warden conversion as
the shared default; retain Outrider and existing assets. Operator budget is
data-driven at 18,000 triangles. Actual captures exposed reversed IQE winding:
repair triangle indices in the existing runtime GLBs without redownloading or
reconverting; correct the importer for future reproducibility. Keep full rig
and source textures, disable procedural crouch/bounce offsets for authored
Warden animation, and explicitly retain the contemporary military art gap.

### 2026-11-21: Authoritative practice gunsmith and private durable builds

Extend the existing town practice range with seven catalog classes and bounded
compatible attachment data. Never add client-selected handling/rewards: resolve
IDs on Go, preserve per-weapon ammo/cadence and publish only equipment selections.
Use five player-scoped PostgreSQL JSONB presets in migration 9; revalidate when
loading and retain the additive version-one protocol. Weapon contours remain the
existing original art; production firearms and weapon-specific reload animations
are separate art work.

### 2026-11-21: Fit weapon views to Warden instead of legacy hand joints

Use shared authored receiver grips and configured palm bones in character-space
units. Fit long-weapon grips to the animated palms; solve both arms for a compact
pistol and preserve wrist orientation. Cache native modifier palm transforms
before Godot restores its temporary skeleton poses. Keep licensed arm carry
while retargeted slide/dodge animates torso/legs, and hide weapons during hand
traversal. Scopes magnify the actual game camera; receiver art is hidden during
magnified first-person aiming so it cannot cover the sight. These changes do not
claim universal production IK or detailed firearm assets.

### 2026-11-22 — Resume shooter authority and protect the social town

Live player damage is opt-in in an authored arena; practice shots and breakable
world windows remain available outside it, without altering mission rewards or
saved wardrobe/loadouts. Glass destruction is bounded ephemeral zone state,
published on snapshots/reconnects, and admits only authored clear traversal paths.
Unknown materials block bullets. Existing open cafe traversal is preserved; the
counter-blocked back window is excluded from new vaults. Original Warden stays
until a contemporary replacement is licensed and verified in both clients.
Corrective snapshots preserve sequence monotonicity; rejected actions are
recoverable. Local/native/browser art acceptance uses software rendering and
cannot stand in for Windows/Android hardware acceptance.

### 2026-11-22 — Original compact arsenal and roof support

Use original CC0 firearm GLBs with batched textured PBR surfaces and authored
sockets, retaining Warden until a licensed contemporary replacement is acquired
and verified. New attachments/loadout fields remain additive JSON; finite reserves
and magazine changes conserve rounds. F8/F9/F10 avoid the existing browser B/V
wave/view bindings. Looking up requests a jump/grip instead of a window vault.
Native support uses a 1e-5 metre tolerance for float32 positions; Go stays canonical.
Source art and hardware performance remain explicit production gates.

- 2026-11-23: Touch sprint/tactical sprint toggle on press, retain movement/fire
  ownership across releases, and reset on focus/session loss. Desktop Shift
  remains held. Native physical movement is sampled independently of modifiers.
  Damage feedback uses new accepted shot sequences and server health; zero-damage
  protected hits never create a damage number. Embedded play assets revalidate
  after rebuilds so refreshed sessions receive the current control handlers.

- 2026-11-23: Shotgun damage is a per-cartridge budget, divided over eight
  server-derived rays. Seed and spread come from accepted server sequences and
  authored content. Health and private damage feedback use the combined accepted
  contacts; clients never report hits or choose the pattern.

- 2026-11-23: Incoming hit feedback derives only from decreases in authoritative
  HP, accumulates rapid hits, scales to the published maximum, and clears on
  session changes or respawn. A trailing bar and low-health warning preserve the
  visible consequence of a hit without predicting health. Choose one whole-body
  yaw per frame: traversal contact direction takes priority, firing aligns with
  the shot, and aiming/first-person viewing smoothly follows the camera. Movement
  cannot apply a second competing turn while strafing. Accepted fire timing also
  preserves server-facing direction when a discrete shot arrives between inputs.


- 2026-11-23: Replace block-built firearms with licensed, attributable artist GLBs
  while preserving metre scale, compatible grip/muzzle sockets and native/browser
  identity. Bound texture sizes and batch static geometry for mobile budgets.
  Ranger derives from the retained Warden human rig; derivative media keeps its
  CC BY-SA 2.5 licence, with original fitted equipment and independent wardrobe
  materials. These assets improve detail without claiming photorealism.
- 2026-11-23: Foot support uses local two-bone visual IK against authoritative
  collision content. It never modifies accepted positions or grants movement.
- 2026-11-23: Start enemy mission combat with a data-authored solo encounter using
  existing mission ownership, fixed ticks and transactional reward settlement.
  Clients send view/action inputs; the server owns guard AI, cover, health,
  elimination and extraction. Cap lethal damage feedback at actual HP loss.
  Subsequent mission frames omit unchanged geometry after the initial lobby;
  clients retain content for reconnects and native sockets have bounded buffers.

- 2026-11-23: Warm native operator materials before live socket admission so
  initial shader/model work cannot consume the snapshot queue. Keep chat above
  the health HUD. On authoritative death discard pending client movement without
  rewinding sequence counters, and suppress only the corresponding in-flight
  movement error in the HUD. Server rejection and movement authority remain in
  place. Native acceptance awaits logout completion to close requests cleanly.

- 2026-11-23: Separate 60 Hz control/weapon sampling from 20 Hz movement messages.
  Use a monotonic input deadline so native physics catch-up and delayed browser
  timers cannot emit bursts of predicted steps. Local ground rendering may fill
  at most one tick using accepted/predicted velocity and swept collision; it
  never changes the simulation, packets, rewards or traversal. Remove horizontal
  camera damping instead of adding another movement delay. Update native
  procedural sky colours at 4 Hz to avoid per-frame radiance invalidation.
  Browser Medium uses one render pixel per CSS pixel and all quality settings
  adapt their 3D resolution to their selected frame cap, preserving HUD clarity.
  Native Compatibility rendering uses a separate SubViewport under the root HUD;
  bounded 1/2–1/3 resolution fallback needs no renderer migration. Only small
  reconciliation errors decay visually; movement/camera intent has no added
  horizontal damping, and large corrections, death and transfers apply immediately.

- 2026-11-23: Hardware graphics access follows the owning Linux desktop session.
  Use normal session activation and temporary idle inhibition for GPU acceptance;
  do not change device permissions or keep a permanent inhibitor. Record the
  actual GL adapter so software rendering cannot be labelled hardware acceptance.
- 2026-11-23: Warm browser actor/weapon textures and shaders during initial entry.
  Compile with temporary material copies and defer renderer destruction until
  warm-ups settle; cancel remaining texture uploads on logout. Initial graphics
  readiness is latched so later wardrobe/remote streaming cannot stop movement.
  Refresh ordinary HUD data at 10 Hz while accepted health/shots, aim and stance
  changes update immediately; prediction, animation and hit effects keep their
  existing clocks. Cache bone handles per actor, never poses or shared mutable
  skeleton state. Preserve frame-cap phase through RAF jitter/stalls, and permit
  Low's 3D resolution to reach 50% when 70% cannot meet its frame target. Native
  resolution adaptation targets playable 30 FPS rather than blurring a CPU-bound
  scene already above that floor.
- 2026-12-13: While a team match is active, Tab holds the scoreboard (release to
  close) instead of toggling mouse capture; the legacy mouse-capture Tab toggle
  applies only when no match is active. A Scores button in the score bar gives
  touch users the same toggle. Kill-feed dedupe resets on every snapshot so a
  gateway restart (which restarts the server sequence) cannot wedge the feed.

- 2026-12-18: Add prone as a first-class authoritative stance rather than a
  client-side pose. `locomotion.Intent` accepts `prone`, zones author `prone`
  (relative speed, default 0.22, never above `crouch`) and `prone_recovery`
  (default 0.45 s), and `State.stance_recovery` denies `sprint`/`tactical` while
  standing up. Prone cannot be entered airborne but survives a fall that started
  prone, keeps its own `mode` while aiming/firing/idle so clients pose a real
  lying operator instead of lowering a standing mesh, and uses a low
  yaw-elongated head/body/limb hitbox with a 0.36 m eye height. Horizontal
  collision height stays shared with crouch; height-aware collision remains an
  open extension documented in tactical-movement.md.

- 2026-12-18: Derive animation rate constants from the shipped clips instead of
  guessing. Forward kinematics over `ranger.glb` shows the run family sweeping
  planted feet at ~3.16 m/s while `animation_speeds` claimed 2.47, so every run
  played ~28% too fast and the feet scrambled; `run/jog/sprint/tactical` are now
  3.16 and a browser unit test measures each clip's planted-foot speed against
  `content/client_hub.json`, failing if they drift more than 12% (run family) or
  25% (walk family). Verified by reverting the values: the test fails at 21.7%.

- 2026-12-18: Present remote actors on one time base. Position has always been
  rendered 250 ms in the past while yaw, move direction and stance came from the
  newest packet, which is what made the body turn and change stance a quarter
  second before it moved ("delayed legs"). `actor.gd` now samples the leg-driving
  fields (`mode/ledge/traversal/crouch/sprint/slide/dodge/move/vertical_velocity`)
  with the position and blends them across the same bracketing samples; aim, fire
  and yaw stay immediate so shots do not lag. Remote speed is also smoothed and
  clamped exactly like `characters.js` so both clients agree, and the Godot rig
  gained a 12 cm airborne entry clearance plus gait hysteresis so a 1 cm stair
  wobble can no longer restart the 0.2 s land pose and freeze the legs in it.

- 2026-12-18: Rate and play the clip that is actually on screen. `outrider.glb`
  ships no `jog`, `tactical` or `fall`, and the rig used to keep the previous clip
  while re-rating it with the missing clip's nominal speed; `_resolve_gait()`
  now falls back through `GAIT_FALLBACK` (jog->run, tactical->sprint,
  fall->jump, ...) so playback, `speed_scale` and the reported `animation` all
  agree, and death picks the first pose the model ships (death/fall/land/idle).

- 2026-12-19: Solve the leg chain at runtime instead of editing the GLB. All
  122 nodes of `ranger.glb` carry local animation tracks, so re-parenting
  `foot.*` under `shin.*` would mean recomputing every inverse bind matrix and
  re-exporting a licensed asset. `_solve_arm()`/`solveTargets()` therefore
  detect that `lower` is not an ancestor of `hand` and translate the nearest
  ancestor (the ankle) instead, which keeps foot, toe and IK helper rigid while
  the arm chain keeps its original path. Regression tests in
  `client/tests/leg_ik_test.gd` and `play/tests/foot-ik.test.mjs` assert the
  ankle and toe travel with the foot and that the knee-to-ankle reach is
  unchanged; both fail with only the hierarchy branch disabled.

- 2026-12-19: Snapshot the solver-touched bones around `mixer.update()`.
  three.js only re-applies an animation track when the interpolated value has
  changed (`PropertyMixer.apply` writes the scene graph only on a difference),
  so a held clip such as `idle` never restores a bone that foot IK or weapon
  pose moved. The next solve then read the previous solve's answer as the
  authored pose and the knee-to-ankle reach collapsed from 0.434 to 0.390 after
  one frame. `weapon-pose.js` now exposes `restoreAuthoredPose()` (called before
  the mixer) and `captureAuthoredPose()` (called right after it), so every solve
  starts from the pose the clip asked for. Godot needs no equivalent because its
  `AnimationPlayer` writes tracks unconditionally each frame.

- 2026-12-20: run-and-fire — the sprint-to-fire early returns in
  `world/combat.go` and `missions/encounter.go` withheld the shot itself, so a
  player could not shoot until recovery elapsed. Firing now lands immediately
  from any stance: sprint/tactical drop to `run`, `fire_recovery` is still armed
  (it only delays re-entering sprint speed, per `locomotion/tactical.go`), and
  `ready_ms` reflects weapon cadence only. Clients already mirrored the
  sprint→run drop and gate sending on cadence, so no client change was needed.
  New `TestFiringWhileSprintingLandsShotAndDropsToRun` pins first-shot and
  follow-up behaviour inside the recovery window.

- 2026-12-20: gun effects — shell-casing and muzzle timing derive from
  server-accepted shots (own `state.shots` increments and `shot` events) rather
  than a new `combat.eject` protocol message: the acceptance already carries the
  authoritative timing, the effect is cosmetic-only, and no client field becomes
  trusted. Both clients pool the FX (8 flashes, 3 muzzle lights, 20 smoke puffs,
  16 casings in the browser; 8/2/20/16 in Godot) with zero allocation per shot
  (reused scratch vectors in `shooter.js`); flash 50 ms, light 70 ms, casing
  lifetime 2.2 s with ground bounce and shrink-out. Positions come from the
  baked GLB `muzzle_socket` / `ejection_port` nodes with authored camera-space
  fallbacks before the asset loads. This deviates from the `EjectEvent` message
  sketched in docs/master-build-design.md §1.2/§2 and is recorded here as the
  implemented contract.

- 2026-12-21: operator retargeting roots legacy-derived clips at the IQE
  animation root orientation. The IQE source's rest bind rotation for `origin`
  is 180 degrees yawed from every authored clip; `import_operator.py` used the
  rest rotation for retargeted clips (reload, switch, melee, slide, wave, sit,
  dodge, vault, mantle), spinning the character's back to the aim direction for
  the clip. Retargeted frames now pin `origin` to the authored idle root
  rotation. No runtime rotation hack; both Warden and the derived Ranger GLBs
  were regenerated in the Godot and browser asset trees.

- 2026-12-21: weapon import pipeline — `tools/assets/import_weapon.py` is a
  pure-Python glTF/GLB/OBJ/static-FBX importer and validator (the workspace has
  no Blender or mesh Python libraries). Source `sockets.json` defines the
  muzzle/grip basis, so arbitrary source units and axes normalise to metres,
  Y-up, -Z muzzle, origin at `right_grip` and muzzle at `-length`. Materials
  merge into one embedded-PNG PBR material; voxel clustering decimates to LOD0
  12k–18k, LOD1 mid and LOD2 ≤3k while retaining named sockets and animated
  `magazine`/`bolt`/`slide`/`pump` parts. Both client asset trees receive
  byte-identical GLBs. The validator rejects over-budget exports, missing
  sockets, wrong scale, flipped orientation, non-embedded images and missing
  or malformed `LICENSE.txt`.
- 2026-12-21: LOD registry and approval gate — `content/world.json` gains an
  optional weapon `asset` cross-reference (accepted by the Go `Weapon` struct)
  and `client_hub.json` weapon entries gain `lods`, `approved`, `fallback` and
  candidate provenance. Clients load a LOD only when `approved: true`
  (first-person/preview LOD0, third-person avatar LOD2); otherwise they keep
  the existing `browser_model`/`native_model` fallback, or the procedural
  contour when a new candidate has no legacy model. The current AR-4 entry is
  an explicitly unapproved synthetic test fixture (CC0-1.0, 15,120 / 7,498 /
  2,813 triangles) so shipped models, stats, attachments, FX sockets and saved
  loadouts stay unchanged until the user approves the visual replacement.
- 2026-12-21: each import writes `docs/weapons/<asset>-turntable.png` with
  eight rotating software-rendered views for user approval; `docs/asset-licenses.md`
  is the authoritative model/source/author/license inventory.

- 2026-12-22: Issue 2 locomotion symmetry — the licensed walk/run/walk_back
  clips were authored with different left/right stride length, phase and
  lateral offset (run was ~15% shorter on the right). `import_operator.py` now
  rebuilds symmetric locomotion by averaging the left leg at phase `p` with
  the mirrored right leg at `p+0.5` and deriving the right leg as the mirror of
  the left at `p+0.5`, including `thigh/shin/ankle/foot/toe/knee/IKankle` and
  their differing left/right bind frames. Directional strafe/diagonal clips
  rotate lower-body bones around one fixed mean-hip pivot rather than the
  per-frame hip position, removing the residual asymmetric sway. Warden and
  Ranger GLBs were regenerated in both asset trees and are byte-identical.

- 2026-12-22: measured the rebuilt symmetric clips' planted-foot speeds and set
  `animation_speeds` to walk/crouch/directional 1.05 m/s, run/jog/sprint/
  tactical 3.03 m/s and backward family 0.80 m/s; `max_animation_rate` rose
  from 3.5 to 4.0 so aiming backward at 2.88 m/s stays under the cap (3.6x on
  the 0.80 m/s clip). The gait-rate test now measures circular stance spans
  (the feet are half a cycle apart so one stance wraps the loop boundary) with
  a 5% tolerance.

- 2026-12-22: browser layering and foot IK fixes — full `aim/fire/reload/wave`
  clips were played at equal weight over the gait clip on the same leg bones,
  which normalizes to a 50/50 blend and halves/skews the stride. `characters.js`
  now creates upper-body-only `upperActions` (lower-body tracks filtered out)
  and lower-body-only `lowerActions`; layered playback drives the upper action
  and the gait action underneath. Foot IK in both clients uses a separate
  `plant_height` (0.02 m) from `lift_height`, releases swing feet instead of
  pinning the whole swing range, eases vertical correction out at liftoff, and
  drops unreachable plant targets; while moving, horizontal stride remains
  authored so world-locking cannot snap the foot at toe-off. New browser
  `locomotion-symmetry.test.mjs` and Godot `locomotion_symmetry_test.gd` cover
  raw clips, live layered locomotion with IK, and the toe-off snap; both fail
  on the old asymmetric GLBs.

- 2026-12-22: weapon handling profiles are content-authored per weapon/class
  (`spread`, `move_spread`, `air_spread`, `aim_spread_multiplier`, `switch_ms`,
  `recoil_recovery_ms`). Omitted/zero values retain legacy defaults (300 ms
  switch, 0.4 aim spread scale, 120 ms recovery) so older content stays valid;
  validation bounds each field. The server enforces `switch_ms` through
  `ready_ms` and computes spread with `Weapon.SpreadFor`; clients mirror the
  same math for previews and use `ready_ms`/`recoil_recovery_ms` for viewmodel
  dip and camera recovery. Protocol messages are unchanged.
