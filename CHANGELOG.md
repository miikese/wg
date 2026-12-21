# Changelog

All notable changes to Project Mission. Newest first. Dates are local commit
dates; every entry corresponds to a local commit (nothing is pushed to GitHub
without explicit permission).

## 2026-12-21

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
