# Outrider upgrade — implementation and acceptance

This is an incremental upgrade of Project Mission's existing Go-authoritative
world, Three.js browser playtest and Godot 4.3 native client. The reference images
inspired military equipment, restrained HUD colours and simultaneous controls;
no CODM characters, logos, maps, recordings or textures were copied.

## Movement and inputs

Inspection found that existing held keyboard movement already worked: all 134
baseline Node tests passed, including a ten-second uninterrupted hold. The touch
joystick release reset controller state and called a global input clear. Release
now clears only that joystick's pointer. Fire, aim, sprint and crouch keep separate
source sets for each finger, mouse, keyboard and controller input.

Movement modes sample on the 20 Hz input timer rather than the rendering clock.
With the authored 6 m/s authoritative cap, run is 4.8 m/s, sprint 6 m/s, walk
2.7 m/s, crouch 1.92 m/s and aim 2.88 m/s. Direction combinations are normalized
before applying those strengths. Release intents can bypass stalled prediction
without growing its eight-input replay queue. Server input expiry, jump validation,
wall sliding, bounds and collision continue to apply. Acceleration smoothing is
visual/animation smoothing; horizontal physics still uses the existing fixed step.

PC uses physical WASD/arrows, held Shift sprint, Ctrl crouch, Alt walk, Space jump,
left mouse fire, right mouse aim, R reload outside missions, 1–4 weapon selection,
and C first/third person. Capture mouse or double-click the canvas for continuous
mouse look; Esc releases capture. Browser controller sticks move/look, triggers
fire/aim, left-stick click sprints and R3 jumps. The native client adds a rendered practice range, data-driven first-person weapon contours, synthesized reports, batched obstacle/road rendering, room openings and camera collision, plus left-stick
movement, right-stick look, trigger fire/aim, A jump and Tab mouse capture. R still
revives in the existing partner/group mission contexts.

Android browser controls keep independent movement, look and action pointers.
Settings save sensitivity, inversion, FOV, perspective, graphics preset, 30/60/120
frame cap, touch size and left/right insets on the device. Native touch indices
also retain independent move/look/action roles, with held fire/aim/crouch/sprint
and press actions for jump/reload. Native starts at 30 FPS on mobile and 60 on PC;
its settings UI remains less complete than the browser's.

## Character, animation and presentation

`tools/build_operator.py` reproducibly builds an original 1.9 m operator from
anatomical contour meshes: shaped head/jaw/nose/ears, helmet, smoked eyewear,
communications, carrier, MOLLE bands, magazines, webbing, gloves/fingers, cargo
trousers, knee protection, boots and hydration pack. Its embedded original
128×128 camouflage texture and PBR materials are self-contained in the GLB.

The asset contains 5,908 triangles, sixteen skin joints and twenty-seven authored
clips. Geometry is batched into twelve material surfaces, shared across clones.
Both clients import the same GLB. Browser gait clips blend over 180 ms and scale
playback with movement; lower-body tracks continue while aiming/firing/reloading.
Native loops imported locomotion through AnimationPlayer and blends sampled upper-body tracks after locomotion with SkeletonModifier3D. Owned clothing slots recolour independent operator materials without mutating other actors; modular anchors and authored legacy skins remain supported. Outfit silhouettes still need additional authored meshes.

Idle, walk, run, sprint, directional, jump, crouch, aim, fire and reload are wired
into gameplay. Landing, stand, slide, switch, melee, damage, death and victory clips
are included for subsequent gameplay integration; asset presence is not a claim
that these systems are implemented. This is original mobile-budget stylized art,
not a photorealistic AAA character or motion-capture animation set.

Browser first/third person supports pointer-lock, drag and touch look, sensitivity,
inversion, zoom, FOV changes, recoil and the existing room camera collision. Four
original extruded weapon silhouettes are selected by class, including a sniper
scope, and attach to the operator's hand or first-person camera. Flash/impact
meshes use a fixed pool; weapon reports are short original synthesized sounds.
There are no borrowed commercial weapon recordings.

The graphite/sand HUD provides range ammo, weapon class, crosshair, hit feedback,
practice score, health display, controls and settings alongside existing social,
chat, wardrobe and mission panels. Health is a full-health indicator in the safe
range; practice targets do not damage players. Existing mission timers are kept;
there is no invented PvP match clock.

The original district keeps its roads, furnished buildings, doors, vehicles,
vegetation, home and mission access. New `range_depot` content adds Outrider
Logistics at (-16, -44), an accessible furnished dispatch/supply room with
corrugated siding, a canopy and roof vents. Authored target silhouettes are north
of spawn at 18/26/34 m. Shared JSON drives collisions and interiors. Browser city
surfaces use original locally generated grain with PBR material shading; clock
lighting, fog, warm windows and quality-limited shadows remain active.

## Combat authority

The existing world owner serializes practice actions. Ammunition, selected weapon,
shot count, score, cooldowns and reload deadlines are private server state. Client
intent contains only an action, weapon selection or bounded view angles. The server
uses its player origin and resolves the nearest sphere target with exact horizontal
ray obstruction against world collision, including thin walls. No client hits,
inventory or rewards are accepted. Rifle, pistol, shotgun and sniper differ in
magazine, cadence, reload, range, recoil and damage. Current shots are simplified
single-ray practice hits, including the shotgun; pellet spread/penetration/ballistics
and PvP/PvE combat have not been added.

## Validation and performance

Run `make browser-test`, `make client-test`, `make client-lint`, `make lint` and
`go test -p 1 ./...`. The focused live check is:

```sh
BROWSER_PLAY_URL=http://127.0.0.1:8080 \
  node server/internal/launcher/web/play/tests/shooter-smoke.mjs
```

It checks a loaded skinned operator, held forward/all four diagonals, normalized
run/sprint/crouch, release, moving jump, held fire, reload, weapon switching,
first/third person, four concurrent touch contacts, release ownership and portrait
layout. Screenshots, runtime errors and renderer counters are written beneath
`.devdata/shooter-upgrade/`. `BROWSER_TEST_GPU=1` requests hardware rendering; default
headless SwiftShader results are functional evidence, not Android GPU benchmarks.

Tests also reject forged hit/damage/position/weapon fields, spam beyond cadence,
empty-magazine fire, early reload, through-wall hits and foreign subscriptions;
verify private state, native multitouch ownership, GLB skin/clip/triangle budgets,
clear depot interactions and preserved room collision. The native graphical tests
run on Intel UHD Graphics 600 when a display is available. Godot's headless dummy
renderer cannot exercise this skinned asset reliably, so asset instantiation is a
real-renderer check; touch/state logic remains in headless tests.

Browser Low retains the pre-existing adaptive 70–100% render scale and 30 FPS cap;
HUD resolution is unaffected. Geometry and effects have bounded budgets. No Android
phone or Windows export/signing toolchain was available, so there is no measured
phone FPS or tested APK/EXE claim. Screenshot/reference visual parity is not achieved.

## Remaining work

- Full PvE/PvP missions, enemy AI, player damage/death/respawn, lag compensation and
  durable combat rewards; current combat is a safe, ephemeral practice range.
- Physical slide, vault, mantle/climb, collision-aware crouched height, step/slope
  and vertical navigation; these need authoritative physics extensions.
- Production IK/foot placement, complete action
  transitions and an authored higher-detail character/animation art pass.
- Per-weapon third-person holstering, detailed weapon models and native third-person weapon switching, spatial weapon
  audio, footsteps, richer impact effects and weather.
- Arbitrary draggable touch layouts, customizable keyboard bindings, complete native
  settings, Android/Windows exports and device/hardware performance acceptance.

The upgrade preserves the existing game and adds a tested foundation. It does not
claim completion of every AAA feature in the master specification.

## Verified results (2026-11-20)

- Full sequential Go unit/integration suite passed, including accounts, load bots,
  missions, realtime, houses, wardrobe, social and migrations.
- Focused race checks passed for combat, protocol, world and embedded launcher.
- Exact CI golangci-lint 2.15.0 passed with zero issues; formatting is clean.
- All 142 Node checks passed, including actual GLB parsing, unique animation
  channels, per-actor material isolation and preservation of the wave action.
- Godot 4.3 import, headless state/input checks, real-renderer world/UI/wardrobe
  and operator checks passed. Graphical runs used Intel UHD 600 earlier and Mesa
  llvmpipe in the final environment. Native GDScript lint passed.
- The live browser acceptance passed held directions/diagonals, sprint/crouch,
  moving jump, fire/reload/switching, camera modes and four simultaneous real
  touch contacts. Releasing aim preserved the other held controls. Portrait
  layout had no horizontal overflow. The run reported no runtime exceptions.

Headless browser rendering used SwiftShader. The recorded low-preset sample
reached the 70% resolution floor and rendered below the 30 FPS target; this is
not hardware acceptance. Native graphical correctness checks are also not an
Android/Windows FPS benchmark. Device exports, actual phone measurements and
production art/physics/combat polish remain outstanding.

![Original Outrider operator](media/outrider-operator.png)

![Native town and operator renderer](media/outrider-native.png)

The final live report is [outrider-acceptance.json](media/outrider-acceptance.json).

![Browser game](media/outrider-desktop.png)

![Mobile controls](media/outrider-mobile.png)
