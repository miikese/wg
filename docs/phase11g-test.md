# Phase 11g: furnished rooms and shared sitting

All five shared rooms are furnished from `content/interiors/*.json`, referenced
by their building definitions. The shipped 51 objects cover 19 equipment types.
The store contains clothing racks, shelves, mannequins and a wardrobe mirror;
Mission House has a briefing table and seating; the cafe has tables, chairs,
a sofa and coffee equipment; both apartment lounges include beds, sofas, TVs,
wardrobes and kitchen equipment. These public lounges remain separate from
owned private houses.

Solid equipment uses the same authored, rotated boxes on the server and in
browser prediction/debugging. Rugs are walkable. Validation rejects unknown
types, malformed dimensions/colours, collision outside the visual footprint,
furniture outside the room, blocked seats/interaction anchors, duplicate IDs,
and wardrobe/briefing interactions attached to the wrong building or object.

Press **E**, phone **Use**, or controller **A / Cross** near furniture. Mirrors
open the owned wardrobe; the briefing table opens the existing mission board.
Chairs reserve one seat and sofas reserve two independent seats. The server
checks the current membership, room, proximity and occupancy, then publishes
the anchor, facing and pose. **E** again or movement stands. Transfer, leave,
disconnect and mission admission release reservations. Reconnect starts standing
at the hub spawn. Clients send intent IDs; inventory, rewards, positions and
poses remain server owned. Nearby players see stationary sit/stand changes.

The seated rig bends its knees and rests at the procedural cushion height. Its
camera aims above sofa backs and remains within the room while orbiting.
On seat entry it selects a view into the room if a nearby wall crowds the camera;
subsequent mouse, touch and controller orbit remains available.
Full-body GLBs without a `sit` clip use the procedural rig while seated; assets
with that clip retain cushion offsets and return to their original transform
on standing. Shipped furniture uses 28 instance batches, 292 primitive instances
and 4,992 triangles, with no additional point lights.

## Automated checks

```sh
make browser-test
GOCACHE="$PWD/.gocache" GOMODCACHE="$PWD/.gomodcache" GOPATH="$PWD/.gopath" \
  go test -p 1 ./server/internal/world ./server/internal/protocol \
  ./server/internal/launcher ./server/internal/realtime -count=1
GOCACHE="$PWD/.gocache" GOMODCACHE="$PWD/.gomodcache" GOPATH="$PWD/.gopath" \
  go test -race -p 1 ./server/internal/world ./server/internal/protocol \
  ./server/internal/realtime \
  -run 'Test(Interior|AuthoritativeSitting|LiveSitting|PoseOnly|Furniture|PoseEncoding|SharedFurniture|HouseGatewayIntegration)' \
  -count=1 -timeout 5m
```

The furniture gateway test uses two actual authenticated WebSockets with real
world collision. It verifies admission before joining, two independent sofa
seats, contention errors, shared pose changes, explicit standing, movement
standing, unknown targets and disconnect cleanup. World tests cover canceled
actions, stale memberships, transfer/reconnect cleanup and pose-only publication.
Protocol tests reject forged position/pose fields and verify cache invalidation
and explicit null poses. Browser tests cover authored art, collision, interaction
anchors, knee reset, full-skin fallback and seated camera orbit.

The house gateway regression follows the current content-defined mirror using
collision-safe inputs. Its former fixed outdoor-store route no longer represents
the furnished store and has been replaced. Earlier failed runs are preserved
locally; they are not acceptance evidence.

## Two-tab Chrome acceptance

Start a freshly rebuilt gateway, then run:

```sh
BROWSER_PLAY_URL=http://127.0.0.1:8080 BROWSER_TEST_INTERIORS=1 \
  BROWSER_TEST_REPORT=/tmp/mission-interiors.json \
  BROWSER_TEST_SCREENSHOT=/tmp/mission-store.png \
  BROWSER_TEST_SITTING_SCREENSHOT=/tmp/mission-sitting.png \
  node server/internal/launcher/web/play/tests/buildings-smoke.mjs
```

This drives two separate guests through all five rooms with direction inputs.
It checks shared cafe visibility, contained cameras and faded roofs; both players
use the mirror and briefing table; two sofa seats publish/render sitting through
keyboard and touch actions; E/movement clear both poses; reconnect releases a
seat so the other player can claim it. The report records the actual WebGL
renderer and sampled FPS. Runtime errors fail the run.

Set `BROWSER_TEST_INTERIORS_ONLY=1` to skip the earlier room-entry tour and focus
on furniture. Adding `BROWSER_TEST_SITTING_ONLY=1` checks sitting, camera framing,
standing and reconnect alone. `BROWSER_TEST_WIDTH` and `BROWSER_TEST_HEIGHT`
select the test viewport (defaults 960 × 640).

Low retains its 30 FPS cap and bounded room-light pool. SwiftShader can verify
functional rendering, but the 30 FPS target requires actual GPU measurement.
The prior Phase 11e group timing gate remains separately pending.
