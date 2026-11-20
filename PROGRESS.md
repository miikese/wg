# Project Mission upgrade

Architecture: Godot 4.3/GDScript is the primary Android/Windows client;
Three.js r160 is the independent browser playtest client; both use the existing
Go authoritative gateway, PostgreSQL and Redis. No architecture migration or
player-data migration is planned.

## Inspection

Existing working features: accounts, continuous input, independent touch contacts,
20 Hz world simulation, 5 Hz snapshots, collision, jumping, homes, wardrobe
persistence, social systems, solo/partner/group missions and practice weapons.
Shared original GLB operator has skinning and animation but remains stylized.
Sprint/crouch were client input strengths; dodge/slide physics were absent.
Native prediction only constrained world bounds. Native export presets/templates
and device performance acceptance need work.

## Roadmap and acceptance gates

1. Authoritative tactical locomotion: held run/walk/sprint/tactical sprint/crouch,
   acceleration/braking, stamina, directional dodge, sprint-to-slide, bounded
   cooldowns, collision, replication and prediction in both clients. Validate
   common trajectories, abuse cases, sustained input and real connectivity.
2. Traversal: extend the shared horizontal collision representation with legal
   heights, steps, slopes and designated vault/mantle routes before exposing
   traversal controls. Preserve existing home/mission access.
3. Art/animation: improve original modular operator geometry, clothing textures,
   directional action clips, foot contact and weapon alignment. Included clips
   alone are not completed gameplay features.
4. Native environment/rendering: playable interior/outdoor routes, authored
   modular props, quality-budgeted lighting, material equivalents for WebGL.
5. Native wardrobe showroom/settings: full-body inspection, orbit/zoom/animation,
   inventory/preset persistence, responsive layouts and saved touch controls.
6. Combat/replication/audio: complete handling and replicated actions; expand
   practice combat only with validated damage/reward rules and tests.
7. Builds/acceptance: reproducible Windows and Android exports, independent
   platform tests and actual-device performance measurements.

Each gate requires tests, README/protocol/decision updates and verified commits.
The existing implementation is not the completed premium-game specification.

## Verified tactical movement stage — 2026-11-20

- Shared authoritative acceleration, braking, run/walk/crouch/aim, sprint/tactical
  sprint, stamina, dodge and sprint-to-slide implemented in Go and consumed by
  Godot and Three.js. Home transfers retain costs/cooldowns. Legacy omission
  cannot bypass sprint stamina. Six common trajectory fixtures match all clients.
- Godot now loads expanded authoritative world collision metadata before joining;
  local prediction handles thin walls, rotated boxes, circles and door openings.
- Both clients show replicated slide/dodge states; original GLB now has 28 clips.
- Full Go suite passed; follow-up portal/cooldown tests passed. 149 Node checks,
  native import/unit/graphical checks and both linters passed. Browser live
  acceptance passed 19 checks; native live run/release/sprint/slide/dodge and
  observer acceptance passed against the isolated existing gateway implementation.
- Windows PE export and Android arm64 debug APK built. APK archive checks and
  v1/v2/v3 signature verification passed. Physical Android and Windows execution,
  hardware FPS, public release signing and production art acceptance remain open.
- Live testing found and fixed a lost-dodge packet ordering bug. Slide must finish
  before dodge entry; the acceptance test now waits for the authoritative state.

The next native presentation stage targets a larger interactive wardrobe showroom.
Remaining production systems are still listed in the roadmap; this is verified
progress, not completion of the full premium-game directive.

## Native presentation and build stage

- Replaced the small native wardrobe panel with an interactive full-body showroom,
  category filters, equipment inspection and animation previews; kept all real
  outfit APIs and persistence. Graphical and live outfit tests passed.
- Shared original operator now has 29 clips. Crouched idle keeps legs still;
  slide braces legs/arms, and gait speed follows movement in both clients.
- Full connected Godot scenes found a nullable standing-pose error in the native
  input loop. Normalized standing/legacy poses and added regression coverage.
  Two graphical main-scene clients now pass movement/outfit/mission acceptance.
- Added native Windows/Android export presets, original icon, platform texture
  imports and a reproducible build script with mandatory APK signature checks.
- See docs/upgrade-report.md for evidence, controls, build instructions, measured
  software-renderer limits and the remaining production work.
