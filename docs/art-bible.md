# Art bible and asset list — "wg"

Short art bible plus the full asset list with triangle budgets. Governs all
new military assets; original, fictional content only — no real brands,
trademarks or copied game assets. Companion documents: `docs/asset-manifest.md`
(third-party and original model licenses), `docs/asset-needs.md` (specs code cannot produce),
`docs/art-spec.md` (browser mascot/wardrobe rules).

## 1. Visual direction

Gritty semi-realistic military. Surfaces read as painted steel, worn canvas,
dusty concrete and oxidized metal — high roughness, low gloss, visible edge
wear instead of clean sci-fi panels.

**Palette**

| Role | Colours |
| --- | --- |
| World base | muted olive `#5c6047`, sand `#a89066`, steel gray `#6d7378`, rust `#8a5a3b` |
| Team 1 accent | blue `#3f8fd0` (flags, tracers, HUD marks, uniform tape) |
| Team 2 accent | orange `#e08a3c` (same usage) |
| Danger/UI | off-white `#e8e4d8` text, `#c8452f` damage only |

One accent colour per team, applied only to readable gameplay markers (shoulder
tape, tracer tint, objective markers, kill feed). Never tint whole outfits —
players must identify friend/foe at 100 m on a phone screen.

**Silhouette rules**

- Characters: distinct head/shoulder outline per class (scout = slim hooded
  profile, heavy = wide backpack + bulk, assault = balanced). Test by rendering
  the character as a pure black shape at 100 m scale.
- Weapons: every weapon must be identifiable by outline alone at arm's length;
  two weapons in a class must differ in barrel, magazine or stock shape, not
  only in texture.
- Props: no silhouette thinner than ~8 px at typical play distance; thin detail
  (antennas, wires) is background layer only.

## 2. Technical budgets (mid-range Android)

| Asset class | Triangles (LOD0) | Materials | Texture |
| --- | --- | --- | --- |
| Playable character | 8,000–12,000 | 1 | 1024 atlas (albedo/normal/ORM) |
| First-person weapon | 12,000–18,000 | 1 | shared weapon atlas |
| Third-person weapon | ≤ 3,000 | 1 | shared weapon atlas |
| Environment prop | 200–2,500 | 1 | shared environment atlas |
| Creature | 3,000–6,000, rigged | 1 | shared atlas |

- Every model ships **LOD0 / LOD1 / LOD2**, a collision shape, and no hidden
  faces (delete interior/back faces before export).
- Format `.glb` (glTF 2.0), Y-up, metres, origin at the feet (characters) or
  the grip (weapons). Naming `category_name_lod` (e.g. `weapon_rifle01_lod0`).
- PBR textures: albedo, normal, ORM packed; packed into shared atlases per
  category. No per-object unique 2K textures.
- Godot import and browser GLB rules follow `docs/art-spec.md` (self-contained
  GLB, embedded buffers, named animation clips).

## 3. Asset list

Status: **[done]** = integrated today · **[part]** = exists but incomplete ·
**[new]** = to build.

### 3.1 Characters

| Asset | Count | Status | Notes |
| --- | --- | --- | --- |
| Shared humanoid skeleton | 1 | [done] | ranger/warden rigs already share named bones (`arm_left`, `leg_right`, …) reused for animation retarget |
| Faction A soldiers (assault, scout, heavy) | 3 | [new] | helmet/cap/uniform variants, vest, gloves, boots, backpack per class |
| Faction B soldiers (assault, scout, heavy) | 3 | [new] | same skeleton, mirrored silhouette rules, blue vs orange tape |
| Operator baseline | 1 | [done] | `client/assets/operators/ranger.glb` (12k budget, rigged, PBR atlas) |
| Second faction stand-in | 1 | [done] | `warden.glb` promoted to full faction B base once variants land |
| First-person arms rig + handling clips | 1 set | [part] | viewmodel exists procedurally; needs arms mesh + draw/reload/inspect/sprint/fire/ADS clips |

Animation set per character (all retargetable): idle, walk, run, sprint,
crouch, jump, land, aim, shoot, reload, melee, hit reaction, death ×3, emotes.
First-person arms get their own weapon-handling clips.

### 3.2 Weapons (original designs, 7 classes)

| Class | Target | Exists today | Gap |
| --- | --- | --- | --- |
| Assault rifle | 2 | kr31, ar4 | — |
| SMG | 2 | sm9, smx | — |
| Sniper rifle | 2 | sr7, sr12 | — |
| Shotgun | 2 | sg8, sa12 | — |
| LMG | 1 | lm60 | second design |
| Pistol | 2 | p9, hp8 | — |
| Marksman | 1 | bu30 | (bonus class, keep or fold into sniper) |
| Launcher | 0 | — | class not started |

- The 13 shipped weapon GLBs are licensed artist models written to **both**
  `client/assets/weapons/` and
  `server/internal/launcher/web/play/assets/weapons/`. The procedural contour
  generator (`tools/assets/build_weapons.py`) remains the fallback. New models
  enter through `tools/assets/import_weapon.py` from `assets_src/weapons/<id>/`
  with GLB/FBX/OBJ, `sockets.json` and `LICENSE.txt`; it normalizes to metres,
  Y-up/-Z muzzle with the origin at the right grip, merges materials, emits
  LOD0 12k–18k / LOD1 mid / LOD2 ≤3k, validates and writes both trees.
- Approved replacements bake all seven sockets — `muzzle_socket`,
  `ejection_port`, `optic_socket`, `right_grip`, `left_grip`, `magazine` and
  `underbarrel` — as named nodes. Muzzle flash and shell-eject FX, attachment
  snapping and grips must read these sockets, not hardcoded offsets; older
  models without `ejection_port` keep the authored camera-space FX fallback
  until their approved replacement ships.
- LOD selection is registry-driven: first-person and previews use LOD0,
  third-person avatars use LOD2; unapproved candidates stay behind the shipped
  fallback (or the procedural contour when no fallback exists).
- Per weapon animation set: idle, draw, reload (empty + tactical), inspect,
  sprint, fire, ADS. Attachments (optics 1×/4×/8×, muzzles, grips, magazines,
  stocks, lasers) snap to sockets and change stats via `content` data.
- Skins/camos are texture swaps on the shared atlas, never new meshes.

### 3.3 Environments

| Map | Status | Notes |
| --- | --- | --- |
| Compact urban district (hub town) | [part] | procedural buildings from `content/buildings/*.json` + `content/interiors/`; needs kit trim, signage, 3-lane layout audit |
| Desert outpost | [new] | not started |
| Industrial dockyard | [new] | not started |

Map rules for all three: clear lanes, 3 routes, cover every 8–15 m, two height
levels, spawns out of enemy sight, bounded play area (validated by server
content checks). Modular kit: walls, floors, doors, windows, stairs, roofs.
Background props: crates, barrels, sandbags, vehicle wrecks, barriers, signs,
lamps, antennas, rubble, vegetation, power lines — all in the 200–2,500 tri
budget with shared atlases. Skybox + day/night cycle already exists server-side
(`WORLD_DAY_LENGTH`, `server/internal/world/clock.go`); keep baked lighting
where possible, few real-time lights, fog for depth (existing quality presets
cap dynamic point lights per tier).

### 3.4 Creatures and ambient life

| Asset | Status | Notes |
| --- | --- | --- |
| Birds (scatter on gunfire) | [new] | 3–6k tri, rigged, 1 material |
| Stray dogs | [new] | same budget |
| Rats | [new] | same budget, LOD2 for distance |
| Large hostile animal (PvE boss) | [new] | phases driven by server AI |
| Ambient movers: flags, steam, dust, swinging lamps | [part] | lamps/swing exist procedurally; flags/steam/dust to add |

Behaviour is server-owned (see `docs/ai-design.md`): idle, wander, flee,
attack — client only renders and plays animations.

### 3.5 Audio

Per-weapon fire reports currently synthesize in code (original, bounded
voices). Proposal for recorded SFX library is in `docs/asset-needs.md`
(blocked on approval). Footsteps by surface, reload, ambient loops, 3D
positional audio, menu/match-end music: all original/licensed only.

## 4. Pipeline and testing cadence

1. Author in the repo's generator scripts (`tools/assets/build_*.py`) or import
   through `tools/assets/import_*.py`; never hand-place binaries without a
   reproducible script entry.
2. Export `.glb` → run `python3 client/tools/check.py` (client content sync,
   headless Godot suites) and `make browser-test` for the WebGL path.
3. Frame-rate gate: after each asset batch, measure on the mid-range Android
   device and record FPS in `docs/performance-acceptance.md`; anything below
   30 FPS is fixed before the next batch. Device numbers must come from an
   actual device run — never claim a measurement that was not performed.
4. Every batch updates `docs/asset-licenses.md` (source + author + license) and the
   changelog/README import section.

## 5. Build order (agreed)

1. Art bible + asset list (this document).
2. One character + one rifle + one small map for Godot testing.
3. FPS gate on device → fix → then the rest of the character/weapon/map sets.
4. Creatures and ambient life last (server AI must land first for behaviour).
