# Enemy AI system — design doc (v1, awaiting approval)

Server-authoritative AI for "wg". Classic game AI only: finite state machines,
A*, line-of-sight checks. **No machine learning or LLMs anywhere in combat.**
The Godot/browser clients only render AI characters and play animations; they
never make or influence AI decisions.

This is process step 1 (design doc + package skeleton). Implementation starts
only after approval, in the order: FSM with a standing dummy → perception →
navigation → combat → squads → spawner.

## 1. Goals and constraints

- Believable and fair enemies: visible telegraphing (reaction delay, muzzle
  facing, cover usage), no wall-hacks, no perfect aim on any difficulty.
- Up to **30 AI agents per match on a small VPS**; target **< 10 % of one CPU
  core** for 30 agents (benchmark-enforced).
- Easy to tune: difficulty, vision, hearing, reaction, accuracy all live in
  content JSON, never in code.
- Fits the existing server rules: single authoritative simulation, fixed tick,
  no goroutine per agent, context cancellation, structured logs, config via
  environment variables, content-driven JSON.

## 2. Current state (what this builds on)

| Existing piece | Where | Relevance |
| --- | --- | --- |
| 20 Hz authoritative world loop, one goroutine, command channel | `server/internal/world/world.go` (`TickInterval = 50ms`) | AI must not add goroutines; AI work is scheduled from an owner loop |
| Mission guard NPCs (position, HP, interval fire, `protocol.Entity{Kind:"guard"}`) | `server/internal/missions/encounter.go` | today's "enemy": stateless, no perception/pathfinding — first migration target |
| Spatial interest grid | `server/internal/world/grid.go` | reuse for nearby-player queries and despawn checks |
| Collision / buildings / traversal geometry | `server/internal/world/collision.go`, `buildings.go`, `traversal.go` | line-of-sight raycasts and cover validation |
| Weapon stats per class | `content/world.json` (`zones[0].training.weapons`) | AI uses the **same** weapon definitions as players |
| Entity snapshots to clients | `protocol.Entity` (`messages.go`) | AI replicates through the same snapshot path |
| Load-test bot client | `server/cmd/bot` | *not* AI — stays a test client |
| Godot/browser render entities from snapshots | `client/scripts/*`, `web/play/render.js` | clients need only an animation hint + state |

Open integration question (see §13): AI hosts in `world` zones, in `missions`
instances, or both behind one shared `ai` package. Recommended: one `ai`
package driven by whichever owner loop is active (missions first, world zones
second).

## 3. Architecture

### 3.1 Packages

```
server/internal/ai/
  doc.go          subsystem overview and tick ownership (this skeleton)
  brain/          FSM: states, transitions, grace times, debug logging
  perception/     vision cone, line of sight, hearing, target memory
  navigation/     nav grid, A*, path cache, smoothing, stuck detection
  combat/         cover selection, burst fire, spread/accuracy, reload/retreat
  squad/          groups, roles, attacker slots, callout events
  spawner/        wave/trigger JSON, agent types, despawn rules
  config/         difficulty profiles + tunables loaded from content JSON
```

Each package stays small, dependency direction is one-way:
`config → perception/navigation → brain → combat → squad → spawner` (the owner
loop wires them; no package imports `world` or `missions` — the host passes in
narrow interfaces, so `ai` stays unit-testable in isolation).

### 3.2 Tick loop

- Dedicated AI tick, **default 15 Hz**, configurable
  (`AI_TICK_HZ` env / content value), independent of the 20 Hz physics tick
  and the network loop. One loop for all agents — **no goroutine per agent**.
- Pathfinding is the expensive part: a **worker pool** (fixed size, default 2)
  consumes path requests from a bounded queue with a per-tick budget (max new
  paths per tick, round-robin across agents so nobody starves).
- The host (mission instance or world zone) owns the loop and calls
  `ai.System.Tick(ctx, dt)`; graceful shutdown cancels the context and drains
  the pool.

### 3.3 Agent model

```go
type Agent struct {
    ID, Team           string
    Position, Facing   protocol.Vector / float64   // server-owned
    Health             combat.Health
    State              brain.State
    Target             string            // agent id or player id
    LastKnownPosition  protocol.Vector
    MemoryTimer        time.Duration     // 8–12 s by profile
    Profile            config.Difficulty
    Path               navigation.Path   // current, with next-repath deadline
    Weapon             string            // key into content weapon stats
    Squad              *squad.Squad
}
```

Everything server-owned; clients receive only snapshots (§8).

## 4. Brain — finite state machine

States: **Idle, Patrol, Investigate, Chase, TakeCover, Attack, Reload, Flee,
Dead**.

- Explicit transition table: `from × event → to`, evaluated in a fixed order;
  every transition has a **grace time** (min. time in state, default 150–400 ms
  by state) so agents never oscillate.
- `brain.Step(agent, perception.Sense) Decision` is a **pure function** of the
  agent and its senses; it returns an `Intent` (move target, aim, fire,
  reload, callout). This keeps the FSM trivially unit-testable and is the seam
  where a behavior tree could later replace the transition table without
  touching perception/combat/navigation.
- Debug mode (`AI_DEBUG=1` or per-zone content flag) logs every transition via
  `slog`: `agent, from, to, reason, target, tick`.
- Dead is terminal until the spawner despawns/respawns the agent.

## 5. Perception

- **Vision**: configurable cone (default 100° half-angle by profile) and
  distance (Easy 18 m → Veteran 40 m). Line-of-sight raycast against the
  existing collision geometry; occluded targets are not seen (no wall-hacks at
  any difficulty). Crouched/still players are harder to spot (extra distance
  penalty from movement state — server-derived, never client-claimed).
- **Hearing**: gunshots, explosions and sprinting emit sound events with a
  radius (e.g. gunshot 35 m, explosion 60 m, sprint 12 m). Walls reduce it:
  the event attenuates per blocking volume along the ray (single raycast
  approximation, not full audio propagation).
- **Memory**: last known target position remembered **8–12 s** (profile), then
  Investigate the last position, then back to Patrol. Memory never survives
  beyond the timer and is never fed from client messages.
- **Reaction delay**: 150–500 ms by difficulty before first shot at a *new*
  target; re-acquiring the same target does not re-trigger it.

## 6. Navigation

- **Source**: a navigation grid exported from the Godot map (floor/walkable
  cells + portal links between height levels), shipped as content JSON and
  validated at load (see open question §13-A). Fallback: derive a grid from
  the server's own collision data so AI works before any map export exists.
- **A\*** with:
  - path **caching** (request coalescing: agents targeting the same cell share
    one computation),
  - **per-tick budget** of new paths (worker pool, default 2 workers),
  - **path smoothing** (string-pulling over the grid, then straight-line
    validation against collision),
  - **local avoidance**: separation steering between agents (no full RVO).
- **Stuck detection**: if position progress < 0.25 m over 2 s, repath (and
  bump the blocked cell cost so the next agent avoids it). Blocked paths and
  dead ends resolve through the same repath.

## 7. Combat

- **Cover**: precomputed cover points near the target (cells with blocking
  geometry between them and the target); TakeCover picks the closest point
  that still allows a peek lane. Peek → burst → duck, reload only behind
  cover, retreat to the next cover ring at low HP (profile threshold).
- **Shots are server-side**: spread/accuracy = f(distance, agent movement,
  target movement, difficulty). Accuracy caps at ~0.85 effective at 10 m for
  Veteran and decays with distance — **never perfect aim**, no instant
  flicks (turn rate is clamped).
- **Weapons reuse player stats** from `content/world.json` (interval, damage,
  magazine, recoil) — no parallel AI weapon table.
- Damage flows through the existing authoritative combat path; AI never
  bypasses HP/respawn rules.

## 8. Squads

- Groups of **2–5** agents share target information (one perceived player is
  broadcast to squad members with a short delay) and assign roles:
  **suppressor** (pinned fire, low accuracy), **flanker** (path to the side of
  the last known position), **advancer** (closes when others suppress).
- **At most 3 agents attack one target at once**; the rest HoldCover/Investigate.
- Callouts are events (`"contact", "flanking", "reloading", "low health"`)
  emitted by the squad layer and published to clients as text feed entries
  (and optional audio cues later). Purely informational — never gameplay data.

## 9. Difficulty and tuning (content JSON)

`content/ai/difficulty.json` — profiles **easy, normal, hard, veteran**:

| Field | Easy | Normal | Hard | Veteran |
| --- | --- | --- | --- | --- |
| reaction_ms | 500 | 350 | 250 | 150 |
| accuracy (0–1) | 0.30 | 0.45 | 0.62 | 0.80 |
| damage_mult | 0.7 | 1.0 | 1.1 | 1.25 |
| health | 80 | 100 | 120 | 150 |
| vision_range_m | 18 | 25 | 32 | 40 |
| hearing_range_m | 20 | 28 | 35 | 42 |
| flank_chance | 0.05 | 0.15 | 0.30 | 0.50 |

Validated at content load (range checks like `missions/content.go`); invalid
profiles fail startup with a clear error. **No wall-hack or free-aim bonuses
in any profile.**

## 10. Spawning and missions

`content/ai/spawns/<mission>.json` (loaded by `spawner/`):

- **Waves**: position list, count, agent type, delay, max alive.
- **Triggers**: radius/line-of-sight/mission-step events that start a wave or
  put agents on alert.
- **Patrol routes**: ordered waypoints per group; alert breaks the route.
- **Types**: `rifleman`, `scout`, `heavy`, `sniper`, `boss` (boss has phases
  driven by HP thresholds, re-entering TakeCover/Attack with different
  profiles per phase).
- **Despawn**: agents farther than N metres (default 120 m) from *every*
  player and not referenced by an active trigger are despawned (state freed,
  snapshot entry removed); respawn follows wave rules.

Migration: the existing `GuardDefinition` wave in `missions/encounter.go`
becomes the first `spawner` JSON and its interval-fire loop becomes an `ai`
agent — one enemy type, no behavior regression.

## 11. Performance and safety

- **Benchmark** (`go test -bench` in `ai/...`): 30 agents, full perception +
  FSM + combat step, **< 10 % of one CPU core** per second of sim time; A*
  budget respected (asserted in-test: max N path computations per tick).
- Unit tests per package: perception (cone/LOS/memory), navigation (A*
  optimality on fixtures, cache hits, stuck repath), brain (every transition +
  grace time), combat (spread never exceeds cap), squad (≤3 attackers),
  spawner (wave/trigger/despawn).
- **Debug tools**: a server flag/endpoint dumps agent states
  (`id, state, target, pos, squad, tick`) as JSON for inspection; optional
  client debug overlay shows state labels — behind a debug setting, off by
  default.
- **Never trust the client**: no client message can create, steer, damage or
  query AI beyond normal player input. AI-driven damage is computed with the
  same server rules as player damage. Rate limits unchanged.

## 12. Protocol and client impact

- AI agents replicate through the existing `protocol.Entity` snapshot path
  (`Kind: "ai"`, `Name` from type, `Health`, `Equipment`, `Movement`, `Yaw`).
- Additive, documented fields (protocol v1 extension, `docs/protocol.md`
  updated with the message change):
  - `entity.ai_state` — one of the FSM state names (for the debug overlay /
    kill feed flavor),
  - `entity.anim_hint` — coarse animation hint (`idle/walk/run/aim/fire/
    reload/take_cover/hit/death`) so clients pick a clip without simulating AI.
- Godot + browser: render AI with the existing avatar/rig pipeline (same
  humanoid skeleton per art bible), play the clip named by `anim_hint`,
  tint team accent. No AI logic client-side.

## 13. Open questions (need answers with approval)

- **(A) Navigation source**: export a nav grid from Godot maps (needs a map
  export step + content validation) vs. deriving the grid from server
  collision at startup (zero authoring, coarser)? *Recommendation: server
  grid first (works immediately, no new pipeline), Godot export as a later
  refinement.*
- **(B) Host**: migrate mission guards first (bounded, already replicated),
  then hub/zone free-roam AI? *Recommendation: yes, missions first.*
- **(C) Scope of first playable**: rifleman only with full FSM/perception/
  navigation, or all five types at once? *Recommendation: rifleman first
  (step 2 of the process), types as data-driven variants afterwards.*

## 14. Implementation steps (after approval)

1. ~~Design doc + package skeleton~~ ← this step.
2. **FSM + standing dummy**: `brain` with full transition table, a dummy
   agent that idles/patrols in place, debug transition logging, unit tests.
   *Manual test*: mission with a dummy agent visible in Godot; watch state
   changes via the debug dump endpoint.
3. **Perception**: vision cone + LOS + hearing + memory + reaction delay.
   *Manual test*: walk into/out of view; agent reacts only with line of sight;
   firing nearby pulls its attention.
4. **Navigation**: grid + A* + cache + smoothing + stuck detection.
   *Manual test*: agent chases around a building, never through walls.
5. **Combat**: cover, bursts, spread, reload, retreat.
   *Manual test*: firefight feels fair — visible reaction time, misses at
   range, takes cover when hurt.
6. **Squads**: roles, 3-attacker cap, callouts in the text feed.
7. **Spawner**: wave/trigger JSON, types, despawn; migrate mission guards.

Each step ships tests (`go test ./internal/ai/...`), a manual in-game test
recipe, and a "still missing" list. Full suites run at phase end per repo
rules. No GitHub pushes without explicit permission.
