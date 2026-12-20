# WG master build — design doc (phase 1, awaiting approval)

Data structures, server messages, Godot scenes/nodes, folder layout and risks
for the merged master spec (art + AI + movement + world + sky + aircraft +
ballistics + mounted guns + footprints). This is phase 1 of the phase list in
the master spec; implementation starts only after approval.

Sources of truth while building: this file, `docs/master-roadmap.md` (what is
done), `docs/protocol.md` (wire format), `docs/ai-design.md` (AI detail),
`docs/art-bible.md` (art detail), `docs/decisions.md` (consequential choices).

## 0. Ground truth — what already exists

The repo is a running game, not a greenfield. The spec's systems map onto it
like this (checked against the tree this session):

| Spec area | Exists today | Missing / new |
| --- | --- | --- |
| Authoritative Go server, WS protocol v1, rate limits | ✅ `server/internal/*`, `docs/protocol.md` | lag compensation rewind ≤200 ms |
| Fixed ticks | ✅ sim **20 Hz** (`world.TickInterval`), snapshots configurable (`SnapshotHz`), AI tick planned 15 Hz | spec asks sim 30 Hz — see conflict §7 |
| Movement | ✅ walk/run/sprint/crouch, dodge/slide, stamina, jump/vault/mantle/climb/ledge grips, capsule collision, spatial grid | prone, lean, ladder, soft/hard teammate collision, spawn protection polish |
| Weapons | ✅ 13 GLB weapons, 7-ish classes, attachments + sockets, fire modes, reload/switch server-enforced | launcher class, 2nd LMG, carry states, draw/holster server timing |
| Ballistics | ✅ hitscan with spread/falloff/LOS, server damage, destruction (glass/windows), impact decals, per-material FX | **projectile travel time + gravity/drag**, hit zones, penetration, suppression, tracers cadence, casing pool, mag drop |
| Glass/destruction | ✅ server-authoritative crack/break, climb-through, client FX | falling shard pieces (≤30), light-cover destruction (fences/crates) |
| Characters | ✅ ranger/warden GLBs, shared named skeleton, wardrobe, IK, first-person viewmodel | 2 factions × 3 classes, FP arms rig clips, full animation set incl. prone/vault/carry transitions |
| Buildings/interiors | ✅ procedural kit from `content/buildings/*.json`, doors, furniture, portal-ish room logic | modular 1 m grid kit upgrade, furnished room layouts polish, door kick/breach, 2 new maps |
| Sky/day-night | ✅ server clock `WORLD_DAY_LENGTH`, lighting presets in `lighting.gd` | weather presets, moon/stars/phases, streetlights at dusk, clouds, heat haze |
| Footprints | ❌ none | full system (§4.5) |
| Aircraft / mounted guns | ❌ none | full system (§4.6) |
| AI | 🟡 design + package skeleton committed (`docs/ai-design.md`, `server/internal/ai/*`) | step 2+ (FSM → perception → nav → combat → squads → spawner) |
| Game modes | ✅ practice range, missions (solo/partner/group), match state + TDM HUD, hub | Domination, FFA, campaign 8–10 missions, boss fights |
| Meta | ✅ auth, guest, wardrobe, gunsmith, presets, social/friends/chat, houses | matchmaking, XP/levels/unlocks polish, daily missions, full settings (colorblind/subtitles) |
| Browser `/play` client | ✅ Three.js parity client (must be kept working) | spec mentions only Godot — see risk R6 |

## 1. Data structures (Go, server-authoritative)

Additive types; existing types (`protocol.Entity`, `combat.Health`,
`locomotion.State`, `combat.Loadout`) are extended, not replaced.

### 1.1 Ballistics (new package `server/internal/ballistics`)

```go
type Projectile struct {            // rifles/snipers/launchers
    ID uint64; Owner, Team string; Weapon string
    Position, Velocity protocol.Vector   // integrated at sim tick, gravity + drag
    MuzzleSpeed, Gravity, Drag float64   // per weapon, from content
    SpawnedAt time.Time; TTL time.Duration
    Penetration int                    // remaining material layers
}
type HitZone string                   // "head" | "torso" | "limb" (multiplier map in content)
type Impact struct {                  // what clients render
    Position, Normal protocol.Vector; Material string
    Surface string                     // concrete|wood|glass|metal|soil|sand|water
    Victim string; Zone HitZone; Damage int; Penetrated bool
}
type RayHit struct { ... }            // existing shooting.go logic reused per sub-step
```

Hitscan stays allowed only inside a configured short range for pistol/SMG/
shotgun (content flag `hitscan_range_m`); everything else is a projectile
simulated per **sim tick** with sub-stepped raycasts (no tunneling).

### 1.2 Casings, magazines, decals (server events, client pools)

```go
type EjectEvent struct { Weapon, Socket string; Origin protocol.Vector; Sequence uint64 }
```
Server emits the event (timing from weapon cadence); clients pool **≤64
casings** (spec budget) + dropped magazines on tactical reload, physics is
client-side (cosmetic). Impact decals: client pool with per-material cap and
fade; server only reports impacts.

### 1.3 Destruction and surfaces

```go
type SurfaceState struct {           // already partially exists in world
    ID string; Health, Maximum int; Hits int; Broken bool; Cracks []protocol.Vector
    Material string; Cover bool       // cover=true → destructible light cover
}
```
Windows: crack (hit 1) → shatter (hit 2) → `broken` replicated to everyone.
Structural walls are never destructible (scope cut, §7).

### 1.4 Footprints and ground marks

```go
type Footprint struct {
    ID uint64; Position protocol.Vector; Yaw float64
    Boot, Surface string; PlacedAt time.Time   // fades ≈60 s
}
```
Server keeps a bounded ring (200 marks mobile budget, shared via snapshot
delta on surface types that accept marks: sand/snow/mud/wet; skipped on hard
floors). Tire tracks and rotor wash reuse the same ring with `kind` set.

### 1.5 Sky, time, weather (server state)

```go
type SkyState struct {
    DayFraction float64               // from existing WORLD_DAY_LENGTH clock
    Preset string                     // dawn|noon|golden|dusk|night|overcast
    Weather string                    // clear|overcast|rain|fog|dust_storm
    MissionLock *time.Duration        // missions may freeze time
}
```
Sun direction/colors are **derived client-side** from `DayFraction` (already
the pattern in `lighting.gd`); server sends only the state, never colors.

### 1.6 Aircraft and mounted weapons (new package `server/internal/vehicles`)

```go
type Aircraft struct {
    ID string; Kind string            // jet_flyby|cargo|bomber|heli_transport|heli_attack|heli_supply
    Path []SplinePoint                // authored per mission, server-driven progress t∈[0,1]
    Position, Velocity protocol.Vector; Yaw float64
    HP, MaxHP int; HitZones map[string]int   // rotor|engine|tail multipliers
    State string                      // flying|approach|landed|boarding|damaged|crashing|wreck
    Occupants map[SeatID]string       // door gunner seat reserved now, boarded later phase
}
type MountedGun struct {
    ID string; Position protocol.Vector; Yaw float64
    ArcMin, ArcMax float64; Owner string; Ammo, Belt int; Overheat float64
}
```
No flight simulation: spline + simple state machine, one loop, no goroutine per
aircraft. Boarding/seat system designed now (`SeatID`, entry radius, server
ownership) but implemented in the later phase per spec.

### 1.7 Carry states (weapon lifecycle)

```go
type CarryState string // drawn|lowered|slung|holstered|concealed
```
Server-enforced transitions with draw/holster deadlines (like reload today);
mission JSON declares allowed states/zones. Published on `Entity.Handling`.

### 1.8 AI (frozen; detailed in `docs/ai-design.md`)

`ai.Agent{ID, Team, Position, Facing, Health, State, Target, LastKnown,
MemoryTimer, Profile, Path, Weapon, Squad}`; FSM states Idle/Patrol/
Investigate/Chase/TakeCover/Attack/Reload/Flee/Dead; difficulty profiles in
`content/ai/difficulty.json`; spawner waves in `content/ai/spawns/*.json`.

## 2. Server messages (protocol v1, additive)

All documented in `docs/protocol.md` on landing (filename stays lowercase —
case-insensitive spec reference, see R7). Client→server messages are inputs
only; everything below is server→client unless noted.

| Message / field | Direction | Purpose |
| --- | --- | --- |
| `shot` + `projectiles[]` | S→C | authoritative projectile spawn (id, weapon, origin, velocity) so clients render tracers/bullets |
| `impact[]` on `shot` | S→C | adds `zone`, `penetrated`, `surface` |
| `combat.eject` (or field on state) | S→C | casing/mag-drop event with socket name and sequence |
| `surface_state[]` | S→C | crack/break/cover-destroy deltas (already exists; +`cover`) |
| `footprints[]` | S→C | delta ring of new/faded marks |
| `sky` | S→C | `day_fraction`, `preset`, `weather`, `mission_lock` (on join + change) |
| `entity.carry_state` | S→C | carry state on `Entity.Handling` |
| `entity.ai_state`, `entity.anim_hint` | S→C | AI state + coarse animation hint (per ai-design §12) |
| `aircraft[]` | S→C | snapshots: id, kind, pos, yaw, hp%, state, occupants count |
| `aircraft_event` | S→C | takeoff/landing/crash/siren/drop one-shots |
| `mounted[]` | S→C | id, yaw, owner, ammo, overheat |
| `mount` / `dismount` | C→S | input only; server validates range, arc, ownership |
| `vehicle_damage` | S→C | hit zone + hp change (server-computed) |
| `debug/ai` (HTTP, gated) | — | state dump endpoint, never exposed publicly |

Rate limits and validation apply to every new C→S message (`strictjson` +
existing limiter patterns). No new trusted client fields.

## 3. Godot scenes and nodes

Single shipped scene `client/scenes/main.tscn` (existing pattern: one root,
script-built nodes). New nodes attach under the existing roots, no scene
explosion:

```
Main (main.tscn)                       [existing]
├── WorldView (world_view.gd)          [existing]
│   ├── BallisticTracers (new, ballistic_tracers.gd)   pooled tracer meshes + projectile visuals
│   ├── CasingPool (new, casing_pool.gd)              ≤64 casings + mag drops, surface bounce SFX
│   ├── FootprintMarks (new, footprint_marks.gd)      ring buffer of decal quads, 60 s fade
│   ├── ImpactDecals (existing bits of ballistic_effects.gd, extended per material)
│   ├── AircraftLayer (new, aircraft_layer.gd)        spline-following meshes, rotor audio, shadow
│   ├── MountedGunView (new, mounted_gun_view.gd)     traverse arc rendering, belt feed anim
│   └── SkyWeather (extends lighting.gd)              moon/stars/clouds/weather presets, dusk lights
├── ShooterRange (shooter_range.gd)    [existing viewmodel + FX]
├── Actor/CharacterRig (character_rig.gd, actor.gd)   [existing; + carry-state pose, FP arms rig]
├── OperatorControls (operator_controls.gd)           [existing HUD] + mount prompt, aircraft markers
└── NetClient (net_client.gd)          [existing] decode of every new message above
```

Browser parity (`server/internal/launcher/web/play/`): same node names as JS
modules (`ballistic-tracers.js`, `casings.js`, `footprints.js`, `sky-weather.js`,
`aircraft.js`) — only where the spec's feature is already visible in-game
today; anything new-to-browser lands with its Godot twin in the same phase.

AI debug overlay: `AIDebugOverlay` node (Label3D list of `id/state/target`),
hidden unless the debug setting is on.

## 4. Folder layout

Spec names `server/, client/, assets/, docs/, tools/`. The repo already has
these roles under different names — **no restructure** (rule: preserve working
architecture); mapping:

```
server/            → server/  (cmd/gateway, cmd/bot, internal/*)
client/            → client/  (Godot 4 project)
assets/            → split: content/ (data-driven JSON: world, missions,
                             buildings, ai/, weather), client/assets/ (GLBs,
                             atlases), server/internal/launcher/web/play/assets/
docs/              → docs/    (protocol.md, master-roadmap.md, decisions.md, …)
tools/             → tools/   (assets/build_*.py generators, import scripts)
```

New packages/files this build will add (per phase):

```
server/internal/ballistics/        projectiles, hit zones, penetration
server/internal/vehicles/          aircraft splines, mounted guns, seats
server/internal/ai/…               already skeletoned; filled step by step
content/ai/{difficulty,spawns}/*.json
content/weather/*.json             presets per mission
client/scripts/{ballistic_tracers,casing_pool,footprint_marks,aircraft_layer,
                mounted_gun_view,ai_debug_overlay}.gd
tools/assets/build_*.py            new weapon/prop generators (art bible §4)
```

## 5. Testing and process (per phase)

- Server: `go test` only for changed packages during the phase; full
  `go test ./...`, `make vet`, race run at phase end.
- Client: `python3 client/tools/check.py` (headless Godot suites) +
  `make browser-test` for WebGL modules; render tests when `DISPLAY` exists.
- Manual checklist per phase in `docs/<phase>-test.md` (existing pattern).
- Phone gate: after each visual phase, measure FPS/memory/heat on the real
  mid-range Android device; <30 FPS is fixed before the next phase. Numbers
  come only from an actual device run — never claimed otherwise.
- `CHANGELOG.md` + `README.md` updated every phase; `docs/progress.md` one
  line; local commits only, **no GitHub push without explicit permission**.

## 6. Risks

| # | Risk | Mitigation |
| --- | --- | --- |
| R1 | **Projectile ballistics** on a 20–30 Hz tick can tunnel thin geometry | sub-stepped raycast per tick segment; integration test shooting through glass/doors; hitscan short-range escape hatch per spec |
| R2 | **30 Hz sim** (spec) vs current proven 20 Hz doubles CPU on the small VPS | keep 20 Hz default, make tick configurable, measure with `deploy/load_test.py` before switching (§7) |
| R3 | **Aircraft + AI + projectiles** grow per-tick cost past budget | one loop, worker pool for A*, budgeted projectile sub-steps, 30-bot load test per phase 13 |
| R4 | **Scope**: 10 phases merge 4 old prompts; tempting to build in parallel | strictly one phase, tested, reported, approved; roadmap is the burn-down list |
| R5 | **Asset pipeline** (2 factions, 3 maps, creatures) can blow APK 300 MB / 400k tris | art-bible budgets enforced at import (validator fails over-budget GLBs), atlases, LODs |
| R6 | Spec says "the Godot client"; a second shipped browser client exists | keep `/play` parity for anything user-visible; parity cost counted in phase estimates |
| R7 | `docs/PROTOCOL.md` vs existing `docs/protocol.md` (Linux case-sensitive) | keep lowercase `docs/protocol.md`; spec references treated as the same file |
| R8 | Footprint/decal rings and casing pools can leak on mobile | hard caps (200/64) + pooled nodes + existing quality presets |
| R9 | Destructible cover + penetration changes balance silently | server-only damage math, per-material table in content, unit tests per material |
| R10 | AI fairness (no wall-hacks/perfect aim) regresses under tuning pressure | difficulty profiles are data with validated ranges; accuracy cap asserted in tests |

## 7. Declared conflicts and cuts (budgets kept, per spec rule)

1. **Tick rate**: spec wants sim 30 Hz; the running, tested server is 20 Hz.
   Budget (small VPS CPU) wins → keep 20 Hz default, expose `SIM_TICK_HZ`
   config, revisit after measurement. *Cut: none yet — decision point at phase 2.*
2. **Structural destruction**: spec already scopes it out ("large structural
   destruction is out of scope") → confirmed cut; only windows, light cover.
3. **Vehicles on the ground**: later phase — only seats/entry/damage data
   structures reserved now (spec's own instruction).
4. **Boarded helicopter door gunner**: later phase — seat system designed now.
5. **Full flight simulation**: cut by spec (spline + simple physics).
6. **Folder rename to spec's exact tree**: cut — would break every import
   path and the embedded asset server for no gameplay value (mapping §4).
7. **Night-vision / volumetric clouds / heat haze**: high-tier polish; if a
   phase's phone budget fails, these are the first cuts (flagged, not silently
   dropped).

## 8. Phase mapping and proposed order

Spec phases vs repo state (detail in `docs/master-roadmap.md`):

| Spec phase | State | Proposal |
| --- | --- | --- |
| 1 Design doc | ← this document | awaiting approval |
| 2 Gray-box movement | largely done (prediction/reconciliation/collision live) | **gap-fill phase**: prone/lean/ladder + collision edge cases + 5-min two-player soak test |
| 3 Weapons & ballistics | hitscan done; projectiles/casings new | **next build phase** after approval (also clears the queued muzzle-flash/glass FX milestone) |
| 4 Character & carry states | rig done; carry states + FP arms new | follows phase 3 |
| 5 First house | houses/interiors exist; footprints + breakable-window polish + sound basics new | follows phase 4 |
| 6 Sky & time | day/night done; weather/moon/stars new | follows phase 5 |
| 7 AI | design + skeleton done | resumes at approved step 2 (FSM + standing dummy) — can interleave with 3–6 since it is server-side |
| 8 Aircraft & mounted guns | new | after AI (shares `vehicles` loop) |
| 9 Maps, missions, modes | hub done; urban district map + campaign + Domination new | after 8 |
| 10 Meta & polish | partial; settings/accessibility/QA pass new | last |

**Requested approval**: (a) this design doc, (b) phase order above (build
phase 3 "weapons and ballistics" next, AI step 2 in parallel as server-only
work), (c) the §7 conflict rulings — especially keeping 20 Hz sim until
measured.
