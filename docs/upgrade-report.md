# Verified upgrade report — updated 2026-11-23

The latest continuation replaces the block-built firearms with thirteen licensed
artist models and uses the Ranger derivative of the licensed Warden human rig in
both clients. The original operators remain available. Sprint, independent
movement/fire, accepted damage feedback, shotgun pellets, foot support and the
solo Urban Patrol combat mission are implemented. Earlier sections below are
dated historical evidence, not the current list of limitations.

## Movement, sprint and weapon responsiveness — 2026-11-23

The subsequent hardware performance pass restores normal desktop GPU access,
warms browser textures/shaders before initial control admission, reduces HUD and
bone-lookup overhead, and improves frame-cap/adaptive-resolution handling.
Actual GPU acceptance measures **28.2–29.7 browser FPS in Low** and
**48.3–56.8 native FPS at full resolution**, with sustained authoritative movement,
fire and reloads. All 192 browser checks and both clients' health/mission live
checks pass. See [performance acceptance](performance-acceptance.md) for scope,
raw-report locations, reproduction and remaining platform/device limitations.
The software-rendering figures below describe the earlier pass.

Both clients now sample controls/weapons at roughly 60 Hz while retaining 20 Hz
movement messages. Monotonic deadlines prevent missed timers/native physics
catch-up from sending bursts of predicted steps. Ground rendering fills at most
one tick with swept collision and does not change simulation state. Small
snapshot corrections decay visually; large corrections, death and transfers
apply immediately. Horizontal camera following has no additional damping.
Rifle requests follow the 110 ms weapon cadence within the 16 ms polling interval,
rather than rounding each request up to a 50 ms boundary.

Native procedural sky updates are bounded at 4 Hz. A separate Compatibility
SubViewport scales only 3D under load, leaving root HUD/touch coordinates sharp.
Browser Medium uses native pixel resolution, requests the performance GPU and
adapts resolution at all quality settings, with the selected frame cap as target.

Verification: 29 focused Node cases, launcher tests/vet, scoped GDScript lint and
native cadence/world units pass. Actual main-scene native sprint/fire/release,
health/death/respawn and graphical hub/jump checks pass. The old lighting fixture
now checks the current sky instead of the removed legacy window-material list.
Final browser run/sprint/moving fire/aim and two-client health/death/respawn checks
pass. All nineteen checked live scripts, Ranger and firearm hashes match source;
gateway PID 3230794 is ready on localhost:8080 with existing environment/data.

Native run/sprint measured 4.8/6.0 m/s. Software-rendering samples measured
6–9 native FPS at one-third 3D resolution, and 1–4 browser FPS at 70% resolution.
This session cannot open `/dev/dri/renderD128` (permission denied); the actual
checks use llvmpipe/SwiftShader. These results validate input and authority, and
do **not** establish smooth 30/60 FPS rendering. GPU-enabled browser/native and
physical Windows/Android acceptance remain required. The new development
packages and verified Android signature are recorded in `docs/client-exports.md`.

Logs/reports remain in `.devdata/responsiveness-*` and
`.devdata/handling-browser-report.json`. Earlier exports, assets, accounts,
databases and Git history remain intact; only the verified Go compiler cache was
cleared after focused checks. No push.

## Artwork and combat continuation — 2026-11-23

Firearms now have recognisable receivers, barrels, magazines, sights and stocks,
real metre scale, textured metal/polymer/wood finishes and PBR materials. The M4
uses detailed artist textures; all thirteen native/browser GLBs are identical.
Source attribution and licence details live in `content/weapon_art.json` and the
asset licence files. `tools/assets/import_firearms.py` rebuilds the converted
models from licensed source archives. Textures are bounded at 1024 pixels and
static parts are merged to limit draw calls.

Ranger retains the licensed human face, fingers, skin weights and animation rig,
with a fitted cap, glasses, communications, cloth face covering, plate carrier,
pouches and olive fabric. Wardrobe tints preserve texture detail and the pants
have a separate material. `tools/assets/build_ranger.py` reproduces the derivative;
Warden remains intact. This is a more detailed mobile-budget operator, with
stylized anatomy and procedural equipment; it does not meet a photorealistic
production-character standard.

![Ranger native inspection](media/ranger-inspection.png)

Touch sprint/tactical toggles survive releasing their buttons. Native physical
movement keys and held Shift work independently of fire/aim and UI focus.
Accepted hit damage is shown by the crosshair, and authoritative health drives
incoming-hit feedback. Both clients also show recent `-HP` loss, a trailing
damage bar, low-health warnings and the server respawn countdown. Full-body
shooting turns through 360 degrees without strafing pulling it off the shot angle.
Native startup warms character materials before live admission, and chat leaves
the health HUD clear. Death clears prediction and stale in-flight movement errors.
Shotguns generate eight authoritative pellet rays per
cartridge, consume one round and combine actual contacts. Foot IK in both clients
plants/supports feet against shared collision surfaces and releases airborne;
it only changes visual bone positions.

Urban Patrol has three authoritative guards, cover, ammunition, hit zones,
damage and enemy death. Defeat the guards and return to extraction to earn the
existing transactional receipt of 80 XP and 45 coins. Client interactions cannot
claim guard defeats or heal/redeploy during the mission. Lethal feedback is capped
at actual remaining health. Static mission geometry is sent initially, while
compact subsequent updates retain it in both clients to avoid native packet
buffer overflow. Solo, partner and group delivery/operation missions are retained;
enemy combat is currently supported in the solo encounter only.

![Urban Patrol native gameplay](media/urban-patrol-native.png)
![Urban Patrol browser gameplay](media/urban-patrol-browser.png)

Actual native main-scene acceptance passes movement while holding fire, all three
hostile deaths, reload, extraction and durable rewards. Actual browser encounter
acceptance also passes. Focused server tests cover authority, cover, HP/ammunition,
immutable snapshots, elimination and reward replay. Asset checks verify licence
notices, native/browser identity, outward faces, weights and sockets. Native foot
support and airborne release pass against raised collision geometry.

Final verification ran 177 browser checks, the complete Go suite and focused
native units/graphical/live checks. The full Go run caught a board fixture still
expecting three missions and a 20-player load timing failure under host load.
The board fixture now includes Urban Patrol; both failing cases pass isolated
follow-up runs. Focused mission race checks, Go vet and GDScript lint pass. Twenty-two follow-up
browser checks also pass after the final art/feedback updates. The native socket allows a
bounded 4 MiB / 512-packet startup burst during shader/rig loading.

Current native packages are recorded in `docs/client-exports.md`. The gateway
keeps the existing environment and persistent data at `http://127.0.0.1:8080/play`.
Refresh the browser after a rebuild; play assets revalidate instead of keeping
obsolete controls. Actual captures and acceptance logs are retained in `.devdata`.

The larger production roadmap still includes photorealistic sculpt/texture work,
bespoke per-weapon handling and first-person arms, richer spatial audio/VFX,
projectile travel/drop, lag compensation and partner/group enemy encounters.
Windows execution and physical Android acceptance require devices unavailable
on this host. Software-rendered checks establish correctness, not hardware FPS.

## Movement and multiplayer

Shared Go locomotion now validates run/walk/crouch/aim, sprint/tactical sprint,
acceleration/braking, stamina, camera-relative directional dodge, sprint-to-slide,
duration/cooldown and grounded entry. Continuous holds and normalized diagonals
remain independent of the rendering clock. Go's fixed 20 Hz owner advances
movement once per tick; flooding packets cannot add movement steps.

Both clients predict and reconcile movement mode, velocity, stamina and timers.
The hub, homes and all mission types use the same Go integrator. Thin-wall swept
collision projects blocked velocity onto actual displacement. Home transitions
cancel momentum while retaining costs and cooldowns. Legacy intent omission does
not bypass sprint stamina. Native prediction loads the existing authenticated
expanded world metadata, including building walls and furniture.

Native keyboard/mouse supports WASD, Shift sprint, Z tactical sprint, Ctrl
crouch/slide, Q/G side dodges, X directional evade, Space jump, mouse fire/aim,
R reload, 1–4 practice weapons and C perspective. E interaction/F social are
preserved. Controller and independent touch move/look/action sources remain.
Actual Windows execution and Android-device input acceptance remain pending.

## Models, animation and graphics

The existing original Outrider GLB is shared unchanged in format between clients:
5,908 triangles, sixteen joints, twelve material surfaces. It now contains 29
clips, including a stationary crouch pose, a braced slide and dodge. Native and
browser locomotion timing uses shared authored nominal speeds. Slide/dodge states
are replicated to other players; sprint FOV and slide camera height respond to
movement. The original character remains stylized mobile-budget artwork, requiring
a production sculpt/rig/texture pass to meet the requested realistic standard.

Godot's native wardrobe now has a large independently lit 3D showroom, full-body
framing, mouse/touch rotation, zoom, front/rear inspection, idle/run/sprint/aim
previews, existing-slot filtering, rarity/equipped labels and outfit presets.
Preview changes are local visual inspection; equip/unequip/save/load continue
through the real server APIs. Existing appearance persistence and observer
synchronization are retained. No inventory schema or player-data migration occurred.

![Native operator showroom](media/native-showroom.png)

The showroom adds PBR presentation, warm key/cool rim lighting and filmic tone
mapping. Native texture imports enable Windows S3TC/BPTC and Android ETC2/ASTC
variants. Existing town, interiors, missions and batched environment props are
preserved; this stage does not claim a completed realistic environment redesign.

## Builds

`client/export_presets.cfg` and `client/tools/build_native.py` export the actual
Godot project, with Internet permission, an arm64 Android preset and x86_64 Windows
preset. Artifacts are ignored build outputs:

- `.devdata/exports/windows/ProjectMission.exe` — Windows release export, unsigned.
- `.devdata/exports/android/ProjectMission-debug.apk` — Android debug export,
  locally signed and verified using APK signature schemes v1/v2/v3.

The APK archive contains the arm64 native Godot engine, GDScript bytecode and
synchronized JSON, and excludes test scripts. Windows PE format and build checks
passed. These existing exports predate Warden/gunsmith and were not rebuilt this session.
They are not current upgrade binaries, store releases or physical-device acceptance.
See [native export instructions](client-exports.md) for server addresses and tools.

## Validation and performance

- Full Go suite passed, including accounts, bots, houses, missions, social,
  wardrobe, realtime, persistence and migrations; focused follow-up tests cover
  home cooldown retention and legacy stamina restrictions.
- 149 Node checks passed, including real GLB parsing/material isolation, new action
  clips, gait timing and all six shared movement trajectories.
- Godot import, unit and graphical checks passed. Showroom tests cover full-body
  framing, filters, rotate/zoom, preview animation and correct server commands.
- Native live tests verify equip location checks, preset save/load, observer
  appearances, sustained run/release, sprint/slide and directional dodges.
- Two actual graphical Godot main-scene processes verify accounts, visibility,
  held keyboard movement, wardrobe commands, missions and return to town.
- Browser live acceptance covers 19 checks, including continuous directions,
  diagonal normalization, slide recovery, side dodges, moving jumps, combat,
  camera changes, four simultaneous touch contacts and portrait layout.
- Go/GDScript linters pass. Build/signature/archive checks pass.

Live testing found and fixed a lost-dodge packet ordering bug, plus a native
standing-pose null error that stopped the full scene's input loop. Tests now cover
these paths. The two-window keyboard test explicitly focuses the receiving window
and waits for authoritative movement rather than relying on shader startup timing.

Graphical correctness checks used Mesa llvmpipe and browser SwiftShader. The
software browser sample was below the 30 FPS target (around 2–3 FPS); it is **not**
hardware performance acceptance. Android/Windows device FPS, memory, resolution
and thermal measurements are still required. Geometry budgets and synchronized
fixed-step inputs are verified; playable hardware frame rates are not yet accepted.

## Remaining limitations

- Arbitrary ledge navigation, slopes/steps, climbing, prone and collision-aware
  crouched height. Marked public window vaults/crate mantles now work; current
  mission geometry remains bounds-only.
- Realistic production operators, modular outfits, detailed weapon/environment
  assets, production IK/foot contact and a complete contextual animation set.
- Full authoritative PvE/PvP, enemies, damage/death/respawn, lag compensation and
  combat rewards. Existing shooting remains a safe practice range.
- Expanded face/hair/vest/glove/backpack inventory categories and actual item
  thumbnails; current showroom exposes existing catalog slots.
- Native draggable touch layouts, key remapping, complete quality/settings menus,
  footsteps/spatial combat audio and richer environmental interactions/weather.
- Physical Android and Windows runtime/performance acceptance and release signing.

Follow the staged roadmap in [PROGRESS.md](../PROGRESS.md); included assets or
clips alone are not claims that missing gameplay has been implemented.

## Traversal continuation — 2026-11-21

Selected open cafe windows and marked crates now have authoritative vault/mantle
paths, contextual Space/touch controls and shared authored operator poses in both
clients. The requested Go packages, targeted Node checks and isolated connected
browser mantle/vault acceptance pass. Native scripts parse; native graphical/device
acceptance was not run in this scoped continuation. See [traversal evidence and
browser checklist](traversal-test.md). The remaining production upgrade stays open.

## Warden continuation — 2026-11-21

The previous session had converted and copied a licensed Unvanquished human
operator and started profile wiring; those changes were preserved. Native and
browser now select the existing Warden GLB in gameplay and wardrobe previews.
Runtime GLBs are byte-identical: 11,836 triangles, 122 bones, 29 clips, separate
armor/helmet/head/eye meshes, skinned finger/facial joints and 12 embedded PBR
maps. No source download or full conversion was repeated.

Actual native captures revealed reversed face winding, making the model hollow.
Existing indices were repaired and a normals/winding regression was added. The
6,000-triangle default remains for original fallback art; the shared Warden
profile permits 18,000. Native fall/landing state, looping jog/tactical/fall,
browser one-shot action handling, lower-body masks and authored motion offsets
were corrected. Wardrobe recoloring retains textures and full-skin replacements;
existing clothes remain tints/legacy assets, not newly tailored Warden outfits.

![Warden native showroom](media/warden-native-showroom.png)
![Warden native world](media/warden-native-world.png)
![Warden connected native gameplay](media/warden-native-gameplay.png)
![Warden connected browser gameplay](media/warden-browser-gameplay.png)

The player visibly changes from the original Outrider. Warden is futuristic
armored infantry, **not** the supplied contemporary cap/uniform reference.
Matching that requires a separately licensed contemporary human operator with
a cap, uniform, tactical vest/pouches, compatible hand/weapon poses, and modular
clothes. Current source fingers/facial bones are retained; production facial
controls, terrain-aware foot IK and weapon-specific hand IK remain open.

Validation actually run this session: 27 focused Node checks pass (operator
profile, characters, shooter, traversal); focused Go launcher assets/content
tests pass; Godot import and operator/showroom/world graphical checks pass; two
connected graphical native main scenes pass accounts, wardrobe synchronization,
held movement and mission return. A focused connected Chrome Warden capture
passes with no JS exceptions. The longer shooter smoke reached 15 passing
checks before interruption, so its remaining touch checks are **not** accepted
by this run. Screenshots use llvmpipe/SwiftShader, not device FPS acceptance.

Disk inspection found user quota at 29,164 MiB against a 30,720 MiB hard limit
despite 114 GB filesystem free. Removed only `/tmp/project-mission-go-cache`,
already-extracted Godot/JDK installers and importer bytecode, recovering about
1.15 GB; immediate quota fell to 27,987 MiB and a write probe passed. Source,
models, databases, history, exports and user changes were preserved. The quota
remains above its 20 GiB soft limit with grace, so more user-owned cache cleanup
will eventually be needed.

Focused GDScript formatting/lint passes after restoring gdtoolkit 4.3.3.

## Authoritative gunsmith continuation — 2026-11-21

The existing range already had rifle, pistol, shotgun and sniper cadence/ammo,
reload, obstruction and private scoring. It now also defines SMG, marksman and
LMG handling in shared content. Compatible reflex/4×/8× optics, suppressor,
compensator and vertical grip are resolved on Go, with bounded magnification and
handling multipliers. Five private named build slots persist in PostgreSQL;
save/load validate catalog compatibility and scope identity to the authenticated
player. Configure cannot refill ammunition or bypass switching/reloading. Public
snapshots/deltas carry only equipment IDs, including changes while stationary.

Focused combat, protocol, world and migration suites actually passed, including
owner isolation, a fresh service recovering saved builds, unknown/incompatible
parts, private range state, cooldown/ammo preservation and equipment JSON caching.
Client panels, grip solvers and optics are being verified; this server milestone
does not yet claim client graphical acceptance.

## Client gunsmith and weapon handling acceptance — 2026-11-21

Both actual game clients now expose a gunsmith panel with seven weapon classes,
filtered compatible parts, visible attachments, rotation/zoom inspection, apply,
save and load. Server acknowledgments update equipped builds and status; controls
send real commands. 1× reflex, 4× combat and 8× precision optics alter the actual
camera FOV. The scoped view hides the obstructing first-person receiver and uses
a sight mask over the magnified world. Weapon and part selection is synchronized
through authoritative public equipment snapshots/deltas; private presets/ammo
remain owner-only. The existing local development database was upgraded with
additive migration 9, without dropping or replacing any data.

Warden weapon views use configured skeleton/palm mappings and character-space
units instead of the old `hand_right` socket. Two animated rifle grip points drive
receiver placement; compact pistols use two-bone arm IK with preserved wrist/finger
orientation. A native bone-space error was caught by the hand-contact test and
corrected; both clients now reach the authored 7 cm pistol grip separation.
Slide/dodge retain their torso/leg action while layered licensed carry poses keep
hands on the receiver. Leg/boot armor meshes now recolor their own wardrobe slots.
Weapons hide during vault/mantle so hands are free for traversal.

![Connected native Warden holding a rifle](media/warden-native-weapon-gameplay.png)
![Native gunsmith](media/warden-native-gunsmith.png)
![Browser gunsmith](media/warden-browser-gunsmith.png)
![Native actual scope](media/warden-native-scope.png)
![Browser actual scope](media/warden-browser-scope.png)

Current verification actually run:

- 29 focused Node tests pass: character profiles/meshes, shooter, traversal and
  weapon views, including visible compatible parts, resource reuse and actual
  animated rifle/pistol hand contact across movement poses.
- Focused Go combat/protocol/world/migration suites pass; additional stationary
  equipment publication, authenticated gateway/strict-frame integration and
  production app integration pass. Focused `go vet` and golangci-lint pass.
- Godot import and operator/gunsmith/showroom/world graphical checks pass,
  including native pistol IK; independent multitouch controls pass.
- Connected native main-scene save/apply/load, equipped receiver and actual
  scope camera acceptance pass with inspected screenshots.
- Six connected browser checks pass: Warden render, seven classes, visible
  compatible build save/equip, incompatible scope filtering and load restore,
  actual first-person 8× FOV/capture, and saved build recovery after reconnect.
  No JavaScript exceptions. Scope evidence includes an 8.09° FOV, position
  (0, 1.65, 0), horizontal forward view and actual visible range targets.
- Focused GDScript formatting/lint and shared content synchronization pass.

Idle, walk, jog, run, sprint, tactical carry, crouch/idle, slide, jump, fall/land,
strafe/backward and retargeted vault/mantle states are wired. Jog/run/sprint share
licensed run motion at different rates; directional walks and traversal actions
are derived/retargeted. This is not a separately authored premium clip set.
Flat-ground authored gait timing replaces procedural bob/crouch offsets; arbitrary
terrain foot planting, slopes, and production animation cleanup remain open.

All seven weapons work in the existing **practice range** with authoritative
ammunition, cadence/reload, obstruction and score. This is one weapon per class,
simple original receiver/attachment art, and generic reload presentation. It is
not full PvE/PvP or detailed production firearms; universal clip-free weapon
handling/reloading across all movement poses and equipment is not accepted.

Remaining blockers: a licensed contemporary cap/uniform/vest operator to match
the reference; detailed weapon/modular clothing assets and weapon-specific
animations; terrain foot IK and full visual acceptance of every traversal pose;
physical Windows/Android performance and updated exports. Software rendering
remains around 2 FPS in the browser sample, not hardware performance acceptance.
The earlier full Go/race/device claims apply to their earlier stages; no full
Go/race/browser suite was claimed for this continuation.

## Final local runtime and quota

Code milestones are committed on the existing `main` branch as `c71b2ad`,
`7b948e5`, and `6ef1d00`; nothing was pushed. The original localhost:8080
development gateway was gracefully restarted from the current build with its
original environment and persistent database/Redis directories. Readiness and
the served Warden GLB's exact match to the native file pass. A connected
localhost:8080 gameplay capture passes with no JS exceptions. Refresh `/play`
and log in again because restarting an ephemeral development key ends old logins.

After verification, `go clean -cache` removed only the remaining regenerable
Go compiler cache (about 1.2 GiB). Together with initial cache/installer cleanup,
about 2.3 GiB of disposable files were removed. Final user quota: **27,597 MiB
of 30,720 MiB**, leaving 3,123 MiB hard-limit headroom; filesystem free space
116 GB. A final write probe passes. The 20 GiB soft quota is still exceeded
with two days of grace. This restores working room, not a permanent resolution
of all user-owned disk usage. No source, game assets, user/database data, Git
history, exports or uncommitted work was discarded.

## Resumed shooter and climbing work — 2026-11-22

Resumed the existing uncommitted climbing/weapon-pose work on main. The initial
focused build failed because ballistics referenced undeclared destruction and
respawn fields. Those fields and authoritative shot/life-cycle paths are now
connected. Native actual main-scene movement catches the authored raised crate,
places both palms on the server's hand contacts (measured right contact error 0),
climbs on a second jump input and lands at 2.2 m. Go validates reach, facing,
clearance, fixed-step stamina/time and the complete climb landing path.

Go tests exercise real oriented 3D intersections, material thickness/power/damage
attenuation, concrete/unknown-material blocking, live-fire head/body damage,
private ammo, death/respawn, invalid-angle rejection, glass cracks/break/snapshot
retention and a safe broken-window vault. The first proposed cafe back-window
landing was rejected because it hit a counter; the right-side window instead
uses a clear landing. The original open back-window traversal is preserved.

Focused combat/world/locomotion/protocol suites, the updated shared-jump realtime
integration, and focused Go vet pass. Native import, tactical/jump/multitouch and
licensed operator rendering pass. The browser climbing smoke initially failed
its sprint-to-fire feedback assertion; it is recorded as a failure until fixed
and rerun. Client ballistics rendering and connected two-player acceptance remain
in progress at this milestone. Warden is retained; no asset is redownloaded.

## Connected client acceptance — 2026-11-22

Both clients consume accepted shot events and snapshot/shot destruction updates.
They show oriented authoritative impact marks, bounded particles/glass fragments,
progressive crack lines, hidden broken panes, server HP and functional deployment,
town return and fire-mode controls (F8/F9/F10 or the visible/touch buttons).
Semi-auto release is explicit. Accepted shot/reload timing and aim replicate to
remote upper-body animation while local locomotion stays active. The weapon frame
uses a fixed authored carry/aim/sprint pitch; recoil clips cannot twist its frame.
Both arms solve to its grips and to world contacts while hanging.

Actual connected browser checks pass: sprint really increases speed; firing lowers
sprint and continues movement; Warden catches/climbs the crate; two rendered guests
see matching body damage, ammo, sniper death and respawn; saved 8x build restores;
glass cracks/breaks replicate and a validated vault clears the broken window.
Actual native main scene with a second independent native transport passes ammo,
shot effects, sniper/body damage, death/respawn and observer replication. Native
climbing also passes using real keyboard events, with both contacts below 3.5 cm.
The native check is one graphical game plus a second connected native transport,
not two physical devices. Renderer screenshots are llvmpipe/SwiftShader Linux.

A corrective same-zone snapshot originally reused a sent sequence and marked the
browser session stopped. Input sequences now stay monotonic for the same player;
ordinary rejected actions show feedback and keep the connection usable. Initial
fixed-time smoke assertions were replaced with waiting for authoritative responses;
prior failures are retained above. Focused Node suites, world/protocol tests/vet,
Godot import and gdtoolkit lint pass. Screenshots were visually inspected; the
original Warden remains conspicuously armored/futuristic and does not satisfy the
requested contemporary face/cap/uniform reference. Terrain foot IK, bespoke
reloads/death animation and final weapon art are not claimed by this milestone.

![Native ledge contact](media/shooter-native-grip.png)
![Native connected combat](media/shooter-native-combat.png)
![Browser climb landing](media/shooter-browser-climb.png)
![Browser broken-window traversal](media/shooter-browser-window.png)

## Original arsenal and final movement corrections — 2026-11-22

The thirteen original firearm GLBs replace contour receivers for the current
catalog in gameplay and inspection. Each has independent magazines/action parts,
iron sights, muzzle/optic/grip nodes, original finish texture and PBR materials.
They contain 1,040–2,880 triangles and 61–149 KB each. Both clients use identical
GLB bytes. Original asset license and generation are in `client/assets/weapons/`
and `tools/assets/build_weapons.py`; no external firearm models were downloaded.
These are compact original models with further art refinement needed, not final
photorealistic weapons.

| Class | Original models |
| --- | --- |
| Assault rifle | AR-4 modular, KR-31 classic, BU-30 bullpup |
| SMG | SM-9 compact, SM-X tactical |
| Sniper | SR-7 bolt-action, SR-12 semi-auto |
| Shotgun | SG-8 pump, SA-12 semi-auto |
| LMG | LM-60 belt-fed |
| Marksman | MR-6 precision |
| Pistol | P-9 compact, HP-8 heavy |

Gunsmith filtering and server resolution now include holographic, 2x/3x/6x optics
alongside existing iron/reflex/4x/8x aiming, plus brake, long barrel, angled grip,
stock, extended magazine and penetrator ammunition. Parts appear on the models;
magnification changes world camera FOV. Existing five private saved slots remain
compatible. Finite reserves and effective capacity are private and server-owned;
reload completion needs no extra shot, and magazine changes conserve ammunition.
Generic magazine/action-part motion complements the existing character clips;
bespoke weapon-specific character reload/inspection/switch animation is still open.

Actual browser acceptance equips and fires all thirteen loaded GLBs and confirms
server ammo consumption. It verifies world magnification at 2x, 3x, 4x, 6x and 8x,
and captures the original classic rifle in the game's gunsmith. Actual native main
scene acceptance also equips/fires every model and confirms ammunition. Native
asset/render tests verify sockets and textured meshes; the asset instantiation
check requires a graphical renderer because Godot's headless dummy renderer
reports a null mesh parameter. Its test is therefore `weapon_assets_render.gd`.

Both clients now grip and climb the actual reachable cafe roof, retaining support
at 3.62 m. Looking up selects jump/grip instead of contextual window vaulting.
Native acceptance exposed a float32 prediction error: 3.62 m rounded slightly
below the roof's double-precision height, causing predicted falls and disabling
roof jumps. A 0.00001 m support tolerance fixes native ground/launch checks. The
connected roof test and a repeated-support/follow-up-jump regression pass. Tests
also prove the licensed legs continue cycling below upper-body firing animation.

The final two-browser run passes body damage/ammo, sniper death/respawn, saved 8x
builds, progressive glass damage replicated to both players, and traversal through
the broken window. Precise approach uses simulated controller axes; grip/jump uses
keyboard events. The first precision runs missed approaches under software-render
input latency; the one-shot sniper check also needed the real firing/switch delay.
Those earlier failures are not counted as passes. Native firing exposed and fixed
a crash on `impacts:null` for a miss; all thirteen native shots now pass. Server
impact normals remain valid even when an origin is inside a target volume.

Verification actually run: 48 focused Node tests pass; focused Go combat/world/
protocol/launcher suites pass, updated realtime shared-jump integration passes,
Go vet and the pinned golangci-lint pass with zero issues. Godot import, controls,
jump/support regression, operator/gunsmith/asset/locomotion graphical checks and
connected gunsmith, object/roof climbing, arsenal and combat checks pass. Native
combat uses one actual graphical main scene and a second native transport. Go
fixtures verify glass/wood/thin-metal/concrete thickness behavior and hit zones;
live glass is accepted, while a dedicated visual range for the other materials
has not been run. Full Go/race suites were not rerun in this continuation.

Windows x86-64 and signed arm64 Android debug exports were rebuilt in
`.devdata/exports/shooter-next/`; existing exports were preserved. APK signature
verification passes. ADB reports no attached device, and no Windows runtime is
available here. These are build checks and Linux software-render gameplay checks,
not physical Windows/Android acceptance or hardware performance certification.

![Original browser rifle inspection](media/arsenal-browser-preview.png)
![Original native rifle inspection](media/arsenal-native-preview.png)
![Actual browser roof support](media/shooter-browser-roof.png)
![Actual native roof support](media/shooter-native-roof.png)

### Remaining production gates

Warden remains visible and substantially different from the original procedural
Outrider, but it does not match the cap/contemporary military uniform target. I
inspected SihaGames' [cap-and-uniform character](https://sketchfab.com/3d-models/none-1b30188ed90449fea1777bb17637f54c),
listed as CC BY 4.0 with 35,554 faces and one animation. Its download API returns
401 without authentication. Only small thumbnails were fetched; it has not been
acquired, rig/hand/face/wardrobe verified or substituted for Warden. A usable
licensed contemporary operator file and retargetable movement/weapon poses remain
necessary. The inspected helmeted alternative is not the requested visual target.

Terrain foot IK/true planting, production animation blends and weapon-specific
reloads/switches remain unfinished. Shotguns currently use a single hitscan damage
ray, not a pellet pattern. Enemy AI/mission combat, dedicated death animation,
projectile travel/drop, lag compensation and competitive combat tuning remain
open. Marks/fragments are bounded original effects; smoke, detailed casings,
positional/audio realism and production VFX need further work. Destruction and
practice ammunition are ephemeral server/session state; persisted loadouts and
all existing account/wardrobe/social/mission data are preserved. Hardware/device
acceptance and a full production shooter completion claim remain outstanding.

### Restart and reproduce

The rebuilt gateway is running on `http://127.0.0.1:8080`; refresh `/play` and log
in or choose Guest Play. It uses the existing `.devdata` PostgreSQL/Redis data.
To restart from source, stop the owned background gateway and wait for its embedded
services to exit, then run from `/home/student/wg`:

```bash
pkill -TERM -f '^/home/student/wg/.devdata/shooter-next-gateway$'
HTTP_ADDR=127.0.0.1:8080 make dev
```

Open `http://127.0.0.1:8080/play`. For native play, open `client/project.godot` in
Godot 4.3 and run `client/scenes/main.tscn`, or run the new Windows export on
Windows/install the signed debug APK on Android. Set the login address to the
reachable gateway. Android/another computer needs the host's LAN address and a
gateway bound to `0.0.0.0:8080`; a phone's localhost is the phone itself.

```bash
# Connected browser checks, with the rebuilt gateway running:
node server/internal/launcher/web/play/tests/arsenal-smoke.mjs
node server/internal/launcher/web/play/tests/roof-smoke.mjs
node server/internal/launcher/web/play/tests/combat-smoke.mjs
# Export current source into a separate folder, preserving previous builds:
NATIVE_EXPORT_ROOT="$PWD/.devdata/exports/shooter-next" python3 client/tools/build_native.py all
```

Run live checks sequentially on this software-render host. For progressive glass
acceptance, restart the gateway between runs so its ephemeral window state starts
intact; do not reset PostgreSQL/Redis data. Native live scripts are
`arsenal_live.gd`, `roof_live.gd`, `climbing_live.gd`, `gunsmith_live.gd` and
`combat_live.gd`, run through `client/tools/check.py`'s `run` helper with a graphical
renderer. Exact basic tooling and LAN/device notes are in `docs/client-exports.md`.

The latest controls are Space jump/grip (look up for roofs), a fresh Space press
while hanging to climb, Ctrl/touch crouch to drop, Shift sprint, Z tactical sprint,
Alt walk, Ctrl crouch/slide, right mouse aim, left mouse fire, R reload, 1–7 direct
weapon selection and the Gunsmith for all thirteen. F8/F9/F10 control live fire,
town return and supported modes, with equivalent visible/touch buttons.

### Final runtime, commits and storage evidence

Code milestones are `6ac186a` (world/climbing/ballistics), `e013cb5` (client grips,
replicated handling/destruction), and `05a923f` (original arsenal/optics/ammunition).
The authoritative catalog JSON is finalized with the acceptance record so a fresh
checkout matches the native data and runtime. All commits remain on main; no push.
The final connected native combat run passes on the rebuilt gateway, which remains
ready on localhost:8080. Converted Warden and previous native exports are intact.

Final cache cleanup removed only verified Go build-cache directories: approximately
335 MiB of repository compiler cache initially and 1,078 MiB of default compiler
cache after verification. Before the last cleanup quota was 28,929 MiB; afterward
it is **27,851 / 30,720 MiB**, with **135 GB filesystem free**. A write probe passes.
The **20,480 MiB soft quota is still exceeded with two-day grace**; this is available
hard-quota headroom, not a claim that the account's soft-quota problem is eliminated.
No source, game model, user/database data, previous export, saved loadout or Git
history was deleted. Full test logs and raw captures remain in gitignored `.devdata`.

### Final health runtime acceptance — 2026-11-23

Health milestone `7f24856` is live at `http://127.0.0.1:8080/play` in the owned
`.devdata/combat-health-gateway` process, using the original environment and
persistent PostgreSQL/Redis data. Readiness is HTTP 200 and five live gameplay
modules/styles match the committed revision. Refresh and log in again after the
ephemeral development key restart.

All 179 browser unit cases pass. Six connected browser checks verify actual HP
loss, the trailing bar, death and restored respawn UI without a stale movement
error. Actual native main-scene acceptance verifies the same behavior with chat
clear of the health HUD and clean logout; scoped native units, Go mission/realtime
checks, vet and world lint pass. A real native hit capture is in
`media/health-native-hit.png`. The current Windows/Android builds and hashes are
recorded in `docs/client-exports.md`; Android signatures verify.

Only verified Go compiler caches were removed after verification (about 786 MiB).
Final quota is 29,435/30,720 MiB; the 20,480 MiB soft quota is still exceeded.
Accounts, content, assets, database files, earlier exports and history remain.
Subsequent input-cadence/quality workspace edits belong to an ongoing performance
pass and are preserved; these frozen health builds do not claim that pass. No push.
