# Phase 11 browser playtest acceptance

The gateway embeds plain HTML/CSS/ES modules at `/play`. Canvas 2D projects
placeholder cuboids into an isometric 3D view and also supports top-down rendering.
No frontend packages, CDNs, fonts, art downloads or debug-world feeds are used.
Run the two-tab steps in [README.md](../README.md#browser-playtest-phase-11).

## Automated checks

- Go tests cover the served page/modules, launcher link, missing-asset responses,
  configured rendering metadata, access-vs-refresh credentials, query rejection,
  browser Origin/protocol boundaries, private-token non-echo and real authenticated
  WebSocket movement. Production gateway integration verifies `/play` too.
- Six Node model cases exercise normalized speed/bounds, acknowledgment replay,
  bounded/stalled prediction, delayed interpolation, appearance retention/clear,
  instance isolation, in-flight transfer sequences, solo/group reconnect graphs,
  terminal movement stop and all clock phases/day wrap.
- Full uncached sequential backend normal verification passes all 20 tested
  packages, including all existing bot/social/mission/persistence/migration flows.
  Exact CI golangci-lint 2.15.0/vet, Node syntax/model checks, native headless Godot
  checks and saved gdtoolkit lint pass. Full uncached race verification passes all 20 tested backend packages with no data races.
- Pinned govulncheck 1.1.4 with the repository toolchain reports zero reachable or
  affected imported-package vulnerabilities. It discloses 23 advisories in unused
  portions of required modules, consistent with the accepted launch scan.

## Real browser checks

Chrome 145.0.7632.109 is driven through its built-in DevTools protocol using Node's
native WebSocket. Each run owns its headless Chrome process/profile and creates
two fresh accounts through the actual UI. It sends keyboard inputs rather than
positions, and checks received authoritative frames. No bearer tokens are written
to artifacts. Local results/screenshots remain in gitignored `.devdata`.

The complete UI flow covers registration/character creation, simultaneous interest
visibility, keyboard movement, 3D/top-down/minimap rendering, private house entry,
mirror equip/unequip/save/load, public outfit visibility after exit, directed
friendship acceptance, party invitations, literal zone/party/whisper chat, solo
readiness/objectives, actual socket replacement/resume, exactly specified reward
results, cleanup, logout and existing-account character selection.

Focused runs additionally pass:

| Mode | Verified behavior |
| --- | --- |
| `layout` | 390px viewport has no horizontal overflow; both accounts log out and an existing owned character can re-enter. |
| `clock` | A real 20-second server day reaches dawn/day/dusk/night; the visible clock and canvas ambient colours change. |
| `night` | Two humans pair through the queue, ready, share pings and clean up; an eight-slot group is created/shared/joined, retains its exact roster requirement, then cleans up. |

The group browser check joins two of eight required slots and does not claim a
completed eight-player browser operation. Existing normal/race backend bot tests
cover complete solo, queue/invitation/NPC partner and 8/9/20-player group mechanics.
Mobile screenshots verify layout; the playtest controls use a keyboard.

## Reproduce

With Node 22+ and Chrome already installed:

```sh
GOCACHE="$PWD/.gocache" make dev
# In another terminal:
make browser-test
make browser-smoke
make browser-smoke BROWSER_TEST_MODE=layout
```

For clock checks, restart the owned gateway with
`WORLD_DAY_LENGTH=20s GOCACHE="$PWD/.gocache" make dev`, then run
`make browser-smoke BROWSER_TEST_MODE=clock`. For night checks use the default
24-minute day with `WORLD_EPOCH` set 20 minutes before current UTC, then run
`make browser-smoke BROWSER_TEST_MODE=night`. Restart with normal defaults to play.
Leave default auth/API limits enabled; repeated fresh-account runs may need to
wait for the shared authentication window. Successful registration switches the
form to login so a throttled login can be retried.

Reports are `.devdata/phase11-browser/report-{full,layout,clock,night}.json`;
screenshots include town views, the mirror, result, four clock phases, partner HUD,
group lobby and narrow layout. `BROWSER` selects another installed Chrome binary;
`BROWSER_PLAY_URL` selects an already-running local gateway. The harness stops
its browser, leaving that gateway under the caller's control.

The final original-source race run passes in `/home/student/wg/.devdata/phase11-original-race.log`. Concurrent later-phase Three.js/character/city work is preserved in the shared workspace. The original dependency-free source is independently verified in `/tmp/project-mission-phase11-validation`, served at `http://127.0.0.1:18092/play` with private database/Redis ports 16543/16379. Its two-tab report/screenshots are archived under `/home/student/wg/.devdata/phase11-original-browser/`.
