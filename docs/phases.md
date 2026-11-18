PHASE 0: Foundation
- Monorepo scaffold per the layout. Go module, docker-compose (postgres, redis, server), multi-stage Dockerfile, Makefile (up, down, test, lint, migrate).
- /healthz and /readyz endpoints, config loader, slog setup, graceful shutdown.
- GitHub Actions CI: lint + test.
- Development and tests must not require sudo or Docker; this machine has neither available. Keep `docker-compose.yml`, but make `make up` print `docker compose not available, use: make dev` instead of failing when Docker Compose is unavailable.
- `make dev` runs the gateway with embedded dependencies only when `DEV_EMBEDDED_DEPS=true` and `APP_ENV=development`. Use `github.com/fergusstrange/embedded-postgres` for a real PostgreSQL instance on port 5432 with data in the gitignored `.devdata/` directory and user, password, and database all set to `mission`. Use `github.com/alicebob/miniredis/v2` for Redis on port 6379.
- Provide `server/internal/testutil` as the shared embedded PostgreSQL/Redis test harness so no test needs Docker.
- Serve a responsive, dark game-launcher landing page from `GET /`, embedded with `go:embed`, with the `Project Mission` title, cards, a subtle accent glow, and no external CDNs or fonts. It polls `GET /api/status` every two seconds and displays status, version, uptime, environment, and green/red PostgreSQL and Redis lights.
- Add `GET /api/status`, with tests, returning `{status, version, uptime_seconds, env, dependencies:{postgres, redis}}`.
Done when: `make test` passes without Docker, `make dev` starts the gateway and embedded dependencies under the required development flags, and `/readyz` returns HTTP 200.

PHASE 1: Accounts
- REST: register, login, refresh, logout. argon2id password hashing. JWT access + refresh tokens.
- Migrations: players, characters (name, level, xp, coins), refresh_tokens.
- Rate limiting on auth endpoints, input validation, unit + integration tests.
Done when: a client can register, log in, and create a character.

PHASE 2: Realtime world and day/night
- WebSocket gateway authenticated by JWT. Zone server with a 20 Hz tick loop.
- Messages: join_zone, input(move vector, seq), snapshot/delta, leave.
- Spatial-grid interest management: each player only receives nearby entities.
- Server-side movement validation (speed cap, bounds).
- Server-owned world clock: configurable day length (default 24 real minutes). Broadcast time-of-day on join and every 5s. Emit events: dawn, day, dusk, night.
- cmd/bot: spawn N bots that join and wander. Load test with 100 bots.
Done when: 100 bots run stably and clients receive consistent world time.

PHASE 3: Wardrobe and skins
- Tables: items (id, name, slot[head, top, bottom, shoes, accessory, full_skin], rarity, asset_key, unlock_source), inventory, equipped_outfit, outfit_presets (max 5 per player).
- API/WS: list_inventory, equip, unequip, save_preset, load_preset. Validate ownership server-side.
- Appearance is included when other players spawn or change outfit, with an appearance_version so it is not resent needlessly.
- Seed content/items.json with 30 items across rarities. Items unlock via missions, shop, or events.
Done when: equipping works, other players see the change, and tests cover invalid or foreign items.

PHASE 4: Houses
- Each player owns a private home (instanced interior). Door interaction: enter_house / exit_house with proximity validation.
- Inside is a wardrobe mirror. SERVER RULE: outfit changes are allowed only inside a house or at a clothing-store zone.
- Visit friends' homes by invitation (max 8 visitors); the owner can kick.
- Data-driven house layouts in content/houses/*.json.
Done when: a player can enter their house, change clothes, leave, and the outfit shows in the open world.

PHASE 5: Mission engine
- content/missions/*.json: id, title, type (solo/partner/group), min/max players, time-of-day requirement, objective graph (steps, dependencies, roles), rewards (xp, coins, item drops), fail conditions.
- Mission board API filtered by level and current time-of-day.
- Instance manager: each mission runs in its own goroutine with its own tick. Lifecycle: lobby -> briefing -> running -> success/fail -> cleanup. Handle disconnect/reconnect.
- Objective state machine. Rewards granted in a database transaction, exactly once.
- Implement one solo mission end to end with a bot-driven integration test.
Done when: a bot completes a solo mission and receives rewards exactly once.

PHASE 6: Partner mission "Night Delivery" (2 players, night only)
- Pairing: invite a friend, auto-match queue, or an NPC partner (simple AI) if no match in 30s.
- Co-dependent objectives: partner A distracts/drives while partner B infiltrates; the handoff requires both within range.
- Downed/revive mechanic, shared fail timer, ping markers.
- "Teamwork bonus" reward for staying close.
Done when: two bots complete it together and the NPC-partner fallback also works.

PHASE 7: Group mission "Operation Blackout" (8-20 players, night only)
- Squads of 4 with roles: Hacker, Medic, Scout, Breacher.
- Phases: cut power in 4 districts simultaneously -> breach the vault -> escape. 15-minute timer.
- Difficulty scales with player count. Contribution scoring and per-player rewards.
- Performance target: 20 players at 20 Hz on 2 vCPU, proven by a bot load test.
Done when: 20 bots finish the operation and the load-test results are documented.

PHASE 8: Social systems
- Friends: request/accept/remove, presence via Redis.
- Parties (max 4) with invites. Chat channels: zone, party, family, whisper, with rate limits and a profanity-filter hook.
- Block, mute, and report.
- Families: create, ranks (boss/captain/member), invites, shared vault, base placeholder, family leaderboard.
Done when: all flows have tests and docs/protocol.md is updated.

PHASE 9: Godot 4 client (split into sub-steps, finishing each before the next)
- NetClient autoload implementing docs/protocol.md. Login and character creation screens.
- Third-person free-roam controller in a stylized 3D hub town with client prediction, reconciliation, and interpolation of remote players.
- Day/night: rotate DirectionalLight3D, update WorldEnvironment sky and ambient light, glowing windows at night, all driven by the server clock.
- Modular character rig where each slot swaps meshes/materials. Wardrobe UI with live 3D preview, opened from the house mirror.
- House doors, mission board UI, mission HUD (objectives, timer, partner marker), party/friends/chat UI.
- Placeholder primitives for art; ASSETS.md explains where real assets go.
Done when: two clients can log in, see each other, change outfits at home, and start a mission (manual test notes written if Godot cannot run here).

PHASE 10: Hardening and launch
- Anti-speedhack checks, rate limits, strict input validation, security review checklist.
- Prometheus metrics, structured logs, database backup docs.
- Deployment docs for a VPS with Caddy and TLS. Godot export notes for Android and web.
- Full load-test report and a README with an architecture diagram.

PHASE 11: Browser playtest client
- Serve a dependency-free, go:embed browser client at GET /play, linked from the launcher, using the real versioned REST and WebSocket APIs.
- Account registration/login and character selection/creation; browser-compatible authenticated WebSockets with no tokens in URLs.
- Canvas world view with labelled players/bots, input-only movement, bounded prediction/reconciliation, remote interpolation and minimap. Use a dependency-free 3D projection where practical, retaining a top-down view.
- Server-clock sky/ambient lighting with dawn/day/dusk/night transitions.
- Content-driven house doors, private interiors, wardrobe mirrors, equipment and presets with visible outfit changes.
- Time-filtered mission board, solo/partner/group admission, objective/timer HUD and committed reward results.
- Friends, party invitations and zone/party/whisper chat; placeholder shapes/colours with no downloads or CDNs.
- Served-asset and authentication tests, client logic checks and real headless browser smoke where available; document two-tab play in README.
Done when: full checks pass, make dev serves /play, and two browser tabs can log in, see/move together, change outfits at home, start missions and chat.
