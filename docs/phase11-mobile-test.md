# Phone, controller and guest acceptance

The completed Phase 11b–11d city remains instanced and content-driven. This
follow-up adds phone touch controls, standard browser gamepads and one-click
guest entry. The spawn home facade no longer hides the player; its interaction
anchor and ring retain the server position/radius.

Validation uses the installed Node 26, Chrome and cached Go 1.26.11 toolchain.
No npm, package download, Three.js download or external art is required.

- All 23 browser unit tests pass, covering characters/GLB fallback, city anchors,
  sky/night emission, guest setup/failure/cancellation, analog deadzones, controller
  disconnect/neutral reset, menu repeat and touch capture/cancellation.
- Gateway build, launcher/bot Go checks (`-short`) and scoped `go vet` pass.
- Live mobile/controller acceptance is recorded by `tests/mobile-smoke.mjs`.
  It uses real account/content/WebSocket endpoints on a ready gateway and Chrome
  touch/viewport emulation plus an injected standard controller. This verifies
  browser integration; physical phones/controllers and native consoles are not
  hardware-certified by these checks.
- The `missions` acceptance run passes real guest entry, touch Ready, mission
  startup/leave back to town, two distinct guest tabs, normalized intent and
  logout resource cleanup with no runtime errors or external assets.
- The `phone` acceptance run also passes: portrait city/avatar visibility, exact
  home/wardrobe transfers, two-finger movement and orbit, touch cancellation,
  landscape rendering, controller movement/menu navigation and modal stopping.
  Both complete runs report `passed:true`. Reports/screenshots from this run are
  in `/tmp/mission-mobile-phone` and `/tmp/mission-mobile-missions`. The rebuilt
  local test gateway is at `http://localhost:8081/play`; `/readyz` is ready with
  private PostgreSQL and an isolated test Redis that advances quota TTLs.

From the repository root, with Node 22+ and the repository Go toolchain:

```sh
node --test server/internal/launcher/web/play/tests/*.test.mjs
go test -short ./server/internal/launcher ./server/internal/bot
go vet ./server/internal/launcher ./server/internal/bot
BROWSER_PLAY_URL=http://localhost:8080 node server/internal/launcher/web/play/tests/mobile-smoke.mjs
```

For smaller runs, set `MOBILE_TEST_PART=phone` or `MOBILE_TEST_PART=missions`.
`BROWSER_TEST_OUTPUT` selects a separate screenshot/report directory. Both runs
perform real guest authentication and logout; the phone run covers rendering,
home/outfit, multi-touch, landscape and controller/menu movement. The missions
run covers lobby/start/leave and two independent tabs. Abandoning a mission
returns directly to town; a completed mission retains the existing result flow.

The smoke harness requires a rebuilt, running gateway with `/readyz` returning
200, installed `google-chrome`, and available guest registration quota. It writes
screenshots/report to `/tmp/mission-mobile-proof`, closes its browser and leaves
the gateway running. Local dependency fixtures must advance Redis TTLs so quota
windows expire; live Redis does this normally.

To check manually, open `/play` and choose **Play as guest**. Enter your home,
use the mirror, exit, and start First Delivery from Missions. Ready starts the
mission; walk to its checkpoints and Use/E to interact. Returning from the result
restores town. Two tabs should create different guests. Reload/logout ends guest
access; a regular account retains recoverable progress.

On a phone, test both orientations: left thumbstick walks, a second finger drags
the world to orbit, +/− zoom, Home uses the door and Use handles outfits/checkpoints
or Ready. Release/cancel touch, open a panel and switch apps to check movement
stops. Use HTTPS when opening the gateway from another device.

Pair a standard Xbox/PlayStation-style controller with a compatible browser.
Press a button and return controls to neutral. Left stick walks, right stick
looks, triggers zoom, A/Cross uses/confirms, B/Circle closes, X/Square uses Home,
Y/Triangle opens Missions, and D-pad navigates menus. Test disconnect and focus
loss; resume after returning to neutral. This is browser controller support;
native console builds and console browser compatibility need device testing.

Low retains DPR 1, a 30 FPS rendering cap and disabled shadows. City batches,
triangle limits, exact interaction anchors and clock effects have automated
coverage. The cap is a target, not a measured 30 FPS guarantee on a physical
2-core Celeron or phone; use the existing city budget notes in
[Phase 11d acceptance](phase11d-test.md).
