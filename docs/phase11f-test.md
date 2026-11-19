# Phase 11f: shared enterable buildings

Five ground-floor rooms remain in the public `hub` zone. Walk through their
sliding doorways; there is no transfer, instance or loading screen.

| Building | Hub centre (x, z) |
| --- | --- |
| Thread & Mint clothing store | 16, -16 |
| Mission House | 24, 12 |
| Sunbeam Cafe | -9, -28 |
| West Apartments | -16, -16 |
| Garden Apartments | -24, 11 |

`content/world.json` references `content/buildings/<id>.json`. The world loader
validates these files and publishes resolved building metadata plus generated
wall colliders in authenticated play content. Footprints and rotations use the
existing x/z and Three.js Y-yaw convention. Opening coordinates are metres along
the specified wall and above ground. Doors are 1.6 m wide; windows retain solid
sills because players move on the ground plane.

The renderer cuts real apertures, adds thin frames and transparent glass, and
instances wall and frame geometry. Roof/ceiling and the camera-facing wall fade
for the local occupant. Camera rays retract against solid geometry and ceilings;
room bounds keep the camera inside even while orbiting or selecting Top-down.
Doors slide in response to any nearby player within 2 m. The door gap is always
passable on the server; the panels animate visually and do not create a separate
access permission. Private homes retain their existing server rules.

Room colours and emissive ceiling lights come from content. A fixed pool has four
unshadowed point lights, with at most two enabled at Low and four at other
qualities. Low keeps DPR 1 and the existing 30 FPS cap. No GPU performance claim
is inferred from headless software WebGL; the hardware target needs measurement
on the Celeron's actual GPU. Furniture is supplied in Phase 11g.

## Run the checks

```sh
node --test server/internal/launcher/web/play/tests/buildings.test.mjs \
  server/internal/launcher/web/play/tests/camera.test.mjs
GOCACHE="$PWD/.gocache" GOMODCACHE="$PWD/.gomodcache" GOPATH="$PWD/.gopath" \
  go test -race ./server/internal/world -count=1
```

The Go/Node cases reject unsupported floors, malformed/overlapping openings,
unsafe dimensions, altered generated walls and bad references. All five door
passages and solid side walls are checked in both languages. Camera cases sweep
the full orbit; renderer cases check aperture geometry, fading, doors and the
bounded light pool. World normal/race tests and scoped CI lint pass.

Rebuild/restart `make dev` after browser asset changes, then open `/play` in two
tabs and choose separate guests or accounts. Walk into the cafe together and
observe each other in the same room. Rotate/zoom the camera inside; the roof and
near wall fade while the camera remains within the room. At night look through
the windows from both sides. Press **~** and enable **Colliders** to compare walls
with their outlines. The store and mission marker are now inside their buildings.

The automated two-tab walk uses real direction inputs:

```sh
BROWSER_PLAY_URL=http://127.0.0.1:8080 \
  BROWSER_TEST_REPORT=/tmp/mission-buildings.json \
  node server/internal/launcher/web/play/tests/buildings-smoke.mjs
```

It checks entry into all five rooms without a zone change, camera containment,
roof fading and shared cafe visibility. It records Low quality, observed FPS and
the actual WebGL renderer. `BROWSER_TEST_GPU=1` requests the GL backend instead of
SwiftShader; inspect the recorded renderer before treating FPS as hardware evidence.

The 2026-11-19 two-tab run passes all five entries, camera/fade checks and shared
cafe visibility with no runtime errors or non-intent input fields. Its renderer
is ANGLE SwiftShader and its sampled Low FPS is 1 on this busy host; that is a
software-rendering result, not acceptance of the 30 FPS hardware target. The
Low scheduler additionally has a rounding regression proving 30 scheduled frames
per second on a 60 Hz RAF clock. Local evidence is `.devdata/phase11f-*` and
`/tmp/mission-phase11f-browser.json`.
