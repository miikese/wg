# Movement and rendering acceptance — 2026-11-23

The performance continuation keeps Go authoritative, Godot primary and the
browser client on the existing Three.js r160. Accounts, outfits, saved builds,
missions, receipts and previous exports are preserved.

## What changed

- Browser entry warms player/weapon textures and shaders before controls become
  available. Initial readiness is latched; later wardrobe/remote streaming does
  not suspend movement. Temporary compilation materials and renderer shutdown
  handling keep logout safe while assets are preparing.
- Frame caps retain their phase through RAF jitter. Low starts at normal 3D
  resolution and can adapt to 50% under sustained load, reacting faster to severe
  overload; HUD and touch coordinates stay at their normal resolution.
- Ordinary HUD data refreshes at 10 Hz. Accepted health/shots, aim and stance
  changes refresh immediately. Animation, input, effects and prediction retain
  their existing clocks. Actor labels avoid unchanged text writes, and weapon/
  foot IK caches bone handles separately for each actor.
- Native resolution adaptation prioritizes the 30 FPS gameplay floor, preserving
  full image detail when the scene is already playable. The native mission
  acceptance fixture now awaits logout before releasing its scene.

## Actual hardware measurements

The Intel Celeron N4020 host has Intel UHD Graphics 600. Initial tests used
llvmpipe/SwiftShader because the login screen owned the GPU device. Normal
activation of the existing desktop session restored the device ACL; no device
permissions or group membership were changed. Temporary idle inhibition was
used during acceptance and released afterward. Each performance fixture checks
the actual GL adapter so software fallback cannot pass as hardware acceptance.

Measured five-second samples after initial asset preparation and mode warm-up:

| Mode | Browser average FPS | Native average FPS |
| --- | ---: | ---: |
| Run | 29.7 | 56.3 |
| Sprint | 28.2 | 56.8 |
| Moving fire/reload | 28.2 | 48.3 |
| Moving aim | 29.7 | 49.7 |

Browser acceptance uses Low with a 30 FPS cap and 50% 3D resolution, a desktop
Chrome window and an actual Intel WebGL context. Native uses full 3D resolution
(divisor 1) with an actual Intel OpenGL context. Measurements cover this host and
these scenes; they are not universal hardware or 20-player FPS guarantees.
The browser fire sample includes 27 accepted shots; native includes 24. Both
fixtures check authoritative movement and accepted firing/reload, not just a
rendering loop. CPU profiling is disabled for acceptance measurements.

All 192 browser unit cases, focused native units/lint and launcher tests/vet pass.
Both actual clients pass health loss, death/respawn, Urban Patrol movement/fire,
all guard defeats and durable extraction rewards. Final native mission logout
exits without its previous ObjectDB warning.

## Reproduce

Run the existing gateway, then ensure the owning desktop session can access the
GPU. On this host its session ID is 2 (`loginctl list-sessions`); normal
`loginctl activate 2` restores its graphics access. For the browser:

```sh
BROWSER_TEST_GPU=1 BROWSER_HEADFUL=1 PERFORMANCE_MIN_FPS=28 \
  gnome-session-inhibit --inhibit idle --reason 'Project Mission GPU acceptance' \
  node server/internal/launcher/web/play/tests/performance-smoke.mjs
```

Run `client/tests/performance_live.gd` graphically through
`client/tools/check.py`'s `run` helper with
`NATIVE_REQUIRE_GPU=1 PERFORMANCE_MIN_FPS=28`. `PROJECT_MISSION_URL` and
`BROWSER_PLAY_URL` select a different reachable gateway. Native records its report
under `user://performance-native-report.json`; browser writes
`.devdata/performance-browser-report.json`. `PERFORMANCE_PROFILE=1` additionally
records `.devdata/performance-browser.cpuprofile` for diagnosis.

Windows/Android development packages are listed in [client-exports.md](client-exports.md).
Windows execution and physical Android acceptance still require those platforms;
no Windows runtime or attached Android device is available here.
