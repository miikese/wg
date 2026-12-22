# Changelog

All notable changes to Project Mission. Newest first. Dates are local commit
dates; every entry corresponds to a local commit (nothing is pushed to GitHub
without explicit permission).

## 2026-12-22

### Data-driven per-class weapon handling

- `content/world.json` and synced `client/data/world.json` now author explicit
  `spread`, `move_spread`, `air_spread`, `aim_spread_multiplier`, `switch_ms`
  and `recoil_recovery_ms` for all 13 weapons across 7 classes; every class has
  a distinct handling profile (e.g. snipers draw slower and aim tighter than
  SMGs).
- Go `combat.Weapon` validates these fields and uses `SwitchDelay()` for the
  server-enforced draw/ready window (reflected in `ready_ms`) and `SpreadFor()`
  for authoritative shot spread in `world/shooting.go`, replacing the
  hardcoded 300 ms switch and 0.4 aim multiplier. Omitted/zero values retain
  those legacy defaults. No protocol message shape changed.
- Browser `weapon-handling.js` and Godot `weapon_handling.gd` mirror the server
  spread math and drive viewmodel switch dips from `ready_ms` plus data-authored
  recoil amplitude and recovery windows in both clients' first-person camera
  and weapon viewmodels.
- Tests: Go `TestWeaponHandlingProfilesDriveSwitchAimAndSpread` and
  `TestWeaponContentAuthorsDistinctHandlingProfiles`; browser
  `weapon-handling.test.mjs` (defaults, 13 profiles, curves, viewmodel switch
  and recoil); Godot `weapon_handling_test.gd` (helper + `ShooterRange`
  integration).

### Issue 2 — symmetric locomotion, layered upper body and foot IK

- Root cause: the authored walk/run/backward/strafe cycles had asymmetric
  left/right stride phase and amplitude; the browser layered full
  `aim/fire/reload` clips at equal weight over the gait clip (halving/skewing
  lower-body motion); and both clients' foot IK treated most of the walk swing
  range as planted, pinning feet until a toe-off snap.
- `tools/assets/import_operator.py` now symmetrizes walk/run/walk_back/crouch
  by mirroring the left leg half a cycle later, including helper bones and
  left/right bind-frame correction, and rotates strafe/diagonal lower bodies
  around one fixed mean-hip pivot. Warden and Ranger GLBs were rebuilt in both
  asset trees (byte-identical copies).
- `characters.js` adds lower-body-filtered `upperActions` and lower-body-only
  `lowerActions`; layered aim/fire/reload/wave playback keeps the gait clip
  underneath instead of blending two full-body clips. `content/client_hub.json`
  `animation_speeds` now matches the measured symmetric clip foot speeds
  (walk family 1.05, run family 3.03, backward family 0.80) and
  `max_animation_rate` is 4.0.
- Both clients' foot IK uses `plant_height` 0.02 m separate from `lift_height`,
  releases swing feet, eases the vertical correction out at liftoff, drops
  unreachable plant targets, and preserves authored horizontal stride while
  moving so world-locked feet cannot snap at toe-off.
- Tests: new `server/internal/launcher/web/play/tests/locomotion-symmetry.test.mjs`
  (raw clip phase/amplitude/offset, byte-identical asset copies, live layered
  IK locomotion, toe-off snap) and `client/tests/locomotion_symmetry_test.gd`;
  `gait-rate.test.mjs` now measures wrapped circular stance spans with a 5%
  tolerance. Both symmetry tests fail on the old GLBs.

## 2026-12-21

### Weapon import pipeline with synthetic AR-4 test fixture

- Added `tools/assets/import_weapon.py`: reads GLB/glTF/OBJ/static FBX sources
  with `sockets.json` and `LICENSE.txt`, normalizes to metres (Y up, -Z muzzle,
  origin at `right_grip`), merges materials into one embedded-PNG PBR finish,
  decimates to LOD0 12k-18k / LOD1 mid / LOD2 <=3k, validates budgets, sockets,
  scale, orientation and license, writes byte-identical GLBs to both client asset
  trees, updates the weapon registry, and renders an 8-view turntable.
- Registered the temporary synthetic AR-4 fixture (Project Mission, CC0-1.0;
  25,024 source triangles -> 15,120 / 7,498 / 2,813 LOD triangles) as an
  unapproved candidate behind shipped `ar4.glb`; world weapon entries gain an
  optional `asset` link. Both clients use approved LOD0 for first-person/preview
  and LOD2 for third-person avatars, with legacy/procedural fallback preserved.
  Active shipped scene geometry, draw calls and stats are unchanged until
  approval (`approved` remains false).
- Added `docs/asset-licenses.md`, `docs/weapons/ar4-turntable.png`, Python
  importer/validator unit tests, browser `weapon-pipeline.test.mjs`, and Godot
  `weapon_pipeline_test.gd` / `weapon_pipeline_render.gd`.

### Issue 1 — reload no longer turns the character around

- Root cause: the retargeted operator clips (`reload`, `switch`, `melee`,
  `slide`, `wave`, `sit`, `dodge`, `vault`, `mantle`) in `ranger.glb` and
  `warden.glb` carried the rest-bind `origin` rotation, which is 180 degrees
  yawed from every authored IQE clip. Playing `reload` spun the whole rig to
  face backwards and it snapped back afterwards.
- `tools/assets/import_operator.py` now roots retargeted clips at the IQE
  authored animation root rotation; Warden and Ranger were rebuilt in both
  `client/assets/operators/` and the browser operator assets. Only the 4,624
  bytes of those root keyframes changed; meshes, textures and triangle counts
  are identical.
- Tests: new `server/internal/launcher/web/play/tests/reload-facing.test.mjs`
  (raw GLB root-yaw check on all four shipped asset copies plus a runtime rig
  check over 7 weapon classes and stand/crouch/run/sprint) and
  `client/tests/reload_facing_test.gd`; both fail at 180 deg on the old assets.

## 2026-12-20

### Gun effects — muzzle flash, smoke, shell casings (both clients)

- Muzzle flash now spawns at the weapon's baked GLB `muzzle_socket` (with an
  authored camera-space fallback before the asset loads) instead of a fixed
  point in front of the player, in the Godot viewmodel and in the Three.js
  `/play` client.
- Added a decaying muzzle point light and drifting muzzle smoke.
- Shell casings eject from the `ejection_port` socket with camera-relative
  impulse, gravity, ground bounce, tumble and shrink-out; other players'
  weapons flash and eject too.
- All effects are pooled and bounded (8 flashes / 3 lights / 20 puffs /
  16 casings) with no per-shot allocation; purely cosmetic, spawned only from
  server-accepted shots — no protocol change (recorded in `docs/decisions.md`).
- Sound/impact feedback unchanged and preserved: per-weapon synthesized report,
  glass-break sound, hit spark and hit marker, impact decals. Casing bounce
  audio waits on an SFX asset (`docs/asset-needs.md`).
- Tests: new `gun-effects.test.mjs` (2 cases) and `client/tests/gun_effects_test.gd`;
  full browser suite 206/206, Godot editor compile check OK.

### Run-and-fire — shots land while sprinting (server)

- Sprint/tactical firing no longer withholds the shot: the first shot lands
  immediately, movement drops to `run`, and `fire_recovery` only delays
  re-entering sprint speed (`docs/protocol.md` documents the behavior).
- Regression test `TestFiringWhileSprintingLandsShotAndDropsToRun`.

### Design documentation (approved)

- `docs/master-build-design.md` (merged master spec design: data structures,
  protocol, Godot nodes, folder layout, risks, phase order),
  `docs/art-bible.md` (art direction + asset list with triangle budgets),
  `docs/ai-design.md` + `server/internal/ai/` package skeleton (AI step 1).
