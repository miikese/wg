# Phase 10 security review

Review applies to the single authoritative gateway and bundled content. Tests are
Docker-free. Production settings and proxy boundaries are in [deployment.md](deployment.md).

The Phase 10 govulncheck 1.1.4 scan with Go 1.26.11 initially found five reachable
advisories: GO-2026-6865 (compress), GO-2026-6629/5970 (x/text), GO-2026-5004
(pgx), and GO-2025-3540 (go-redis). After patching to compress 1.20.2, x/text
0.41.0, pgx 5.9.2 and go-redis 9.7.3, the scan reports zero reachable vulnerabilities
and zero affected imported packages. It still identifies 23 advisories elsewhere
in required modules whose affected code this project does not call; this result
is a call-graph assessment, not a claim that every dependency module is advisory-free.
Reproduction is `make security-check`, also enforced in CI.

| Check | Implementation and regression evidence |
| --- | --- |
| Server movement authority | World and solo/partner/group instances accept direction and increasing sequence only. Each tick integrates at most `speed * 0.05s`, normalizes diagonals, clamps content bounds, and expires directions after 250ms. Message floods cannot add displacement. `world.TestMovementAuthority`, mission authority tests, and gateway forged-position tests cover rejection. |
| Unambiguous intent | HTTP bodies are limited to 8192 bytes and WS text frames to 4096 bytes. Shared `strictjson` rejects duplicate keys (including escaped duplicates), mixed-case keys, null values, malformed/trailing JSON, invalid UTF-8, and containers nested beyond 16. Unknown fields and per-message fields/types/ranges are checked independently by account/protocol/social decoders. `strictjson`, account decoder, and protocol hardening tests cover these. |
| Transport abuse | WS token bucket allows 60 frames/s with burst 120, an incoming queue of 32, bounded outgoing queues, 2s server writes, and 5s join deadline. Global/per-player socket caps are atomic, checked before character lookup, and released on every exit. Tests cover bursts, limits, concurrent caps, cancellation, slow consumers, and shutdown. HTTP headers are limited to 16KiB with bounded header/body/idle reads. |
| Shared HTTP budgets | Every `/api/v1/` request, including WS upgrades, consumes `API_RATE_LIMIT` per client IP/window (300/min by default). Authentication has its additional 10/min Redis budget; social/chat have content-declared player budgets. Redis failure closes admission with 503, denied budgets return 429 with `Retry-After`. `httpapi.TestTrustedProxyAndSharedLimits` tests sharing and failure. |
| Proxy trust | Ignore forwarding headers from untrusted direct peers. Explicit `TRUSTED_PROXY_CIDRS` excludes universal `/0`. Versioned API requests from trusted peers require exactly one IP in `X-Forwarded-For`; chains/missing/invalid headers fail 400. Caddy overwrites the header and the gateway port is loopback-only. Local health/metrics need no forwarding headers or API budgets. Independent proxy clients retain independent auth/API quotas. |
| Accounts and session privacy | Salted bounded Argon2id; JWT HS256 signature, issuer, audience, purpose, identity and expiry checks; hashed refresh storage with transactional rotation/replay revocation. Password workers cap memory. Tokens stay in native client memory, never URL/query/storage/logs. Logout revokes refresh sessions; existing access tokens remain valid until expiry. Account/token/integration tests cover wrong purpose, ownership, replay, expiry and concurrent refresh. |
| Ownership and isolation | PostgreSQL ownership, inventory/preset validation, home invitation/proximity/visitor rules, role/objective checks, and private zone/mission audience checks supply authority. UUIDs identify targets, never the actor. Tests cover foreign items/homes/presets, role/graph bypass, private chat and mission visibility. |
| Durable economy | Transactional settlement freezes success and unique per-run receipts; retries cannot mint rewards. Family vault ledger retry keys and rank checks preserve coins. Tests cover concurrent settlement/withdrawals and rollback across all participants. |
| Content and SQL | Validated operator-controlled JSON only; SQL uses parameters for client values. No client filenames, reward quantities, XP, coin balances, transforms or assets are trusted. Content tests reject malformed graphs/layouts/catalogs; migration round trips verify constraints. |
| Browser and operational exposure | Native bearer headers or the Phase 11 `mission.v1` / `bearer.<access JWT>` request subprotocols; only the public protocol is echoed. Browser upgrades require a matching non-null HTTP(S) Origin and reject query credentials, extra protocols and mixed auth. `/play` keeps tokens in each tab's memory and uses existing strict intent/quotas. No permissive CORS. CSP, nosniff, frame denial and no-referrer headers apply; Caddy provides TLS/HSTS. Debug routes exist only in development and metrics remain private. Godot web export adaptation is separate; see [client-exports.md](client-exports.md). |

Operational release checks:

- Set `APP_ENV=production`, `DEV_EMBEDDED_DEPS=false`, a stable random signing key
  of at least 32 bytes, private dependency credentials, and exact trusted proxy IPs.
- Expose only SSH and Caddy ports 80/443; keep gateway, PostgreSQL, Redis and
  Prometheus on loopback/private interfaces. Never trust a client forwarding chain.
- Run all backend normal/race checks, exact CI lint, client tests, and the current
  load harness. Apply migrations before gateway startup; verify readiness and TLS.
- Keep encrypted backups off-host and perform the documented isolated restore drill.
- Retain JSON logs with bounded access/retention; alert on rejection/error rates,
  unhealthy dependencies, slow ticks, connection pressure, and failed backups.
- Patch Go, Godot, PostgreSQL, Redis, Caddy and the host. Run `govulncheck ./...`
  with the pinned supported Go toolchain and current vulnerability database before
  public release. Phase 10 patches reachable driver/Redis/Unicode/compression
  advisories; ordinary lint is not a dependency vulnerability scan.

Limits: this is an implementation review, not an external penetration test or a
DDoS service. One gateway owns a world; horizontal gateway replicas/failover are
not supported. Floods from many IPs still need host/provider limits. Immediate
access-token revocation and a staffed moderation policy remain separate release
decisions; the shipped profanity vocabulary is empty and
reports do not automatically punish players. Collision is currently content bounds,
not server-validated building geometry. Position resets and unfinished missions
fail on restart, while committed inventory, accounts, social state and rewards persist.
