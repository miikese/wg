# Player jumping acceptance

Completed 2026-11-19. Players jump with browser/native Space, phone Jump, and
browser standard-controller R3 in the public world, private homes and running
solo/partner/group missions. The authored arc reaches 0.9 m and lands in about
0.6 s. Jumping releases an occupied seat and preserves horizontal collision.

## Automated verification

- All six affected Go packages pass normal checks: locomotion, protocol, world,
  missions, launcher and realtime (`.devdata/jump-go-final.log`). The final
  launcher asset check also serves the touch action helper with JavaScript MIME.
- Focused `Jump|Flight` race checks pass for locomotion, protocol, world, missions
  and realtime (`.devdata/jump-race-tests.log`). Tests cover authority, input spam,
  held presses, stale sequences, gravity after input expiry, both clients' flight
  messages, landing/cache immutability, collisions, seat release, transfers,
  mission admission and downed-player rejection.
- Go formatting, vet and pinned golangci-lint 2.15.0 pass. GDScript lint passes.
- `make browser-test` passes all 134 cases after the adaptive Low follow-up, plus application/renderer syntax.
  New checks exercise flight reconciliation, remote interpolation, rig animation,
  controller edges, physical Space handling, held movement and multitouch presses.
- `make client-test` passes the complete native headless and graphical checks,
  including local/remote jump rendering. Native exported content matches source;
  building JSON now supports the existing placeholder facade/window lighting.

## Live browser verification

Start a development gateway, then run:

```sh
node server/internal/launcher/web/play/tests/jump-smoke.mjs
BROWSER_TEST_REPORT="$PWD/.devdata/jump-browser/controls-report.json" \
  node server/internal/launcher/web/play/tests/controls-acceptance.mjs
```

Use `BROWSER_PLAY_URL` for another development address. These tests create guest
accounts. Repeated runs can use `AUTH_RATE_LIMIT=1000` on the development gateway
or wait for the existing quota to reset; production defaults are unchanged.

The first complete run verifies two distinct guests, one jump intent per keyboard,
phone and controller press, both tabs seeing takeoff and landing at bounded height,
chat suppression, a 390 px phone layout, solo mission flight, private-home flight,
transfer reset, normalized input-only messages and no browser runtime errors.
The report is `.devdata/jump-browser/report.json`; the phone screenshot is
`.devdata/jump-browser/phone-home.png`.

The final run against the touch-press build verifies continuous movement from
one WASD press with no key repeat, release stopping, shared keyboard/phone/R3
jumping, a second finger jumping while the movement thumbstick stays captured,
holding Space through landing producing one jump, and chat stopping inputs.
Its report is `.devdata/jump-browser/controls-report.json` and its output is
`.devdata/jump-controls-acceptance.log`. Foreground Low rendering samples are
2–3 FPS under SwiftShader; this confirms functionality and does not establish
hardware FPS acceptance. Native hardware rendering checks pass, and the airborne
screenshot is in the Godot user directory as `jump-hub.png`.

The initial browser runner's old-snapshot return predicate and neutral-controller
wait are corrected, and simultaneous source edits' duplicate helper import is
removed. Those failed runs are not acceptance evidence. The complete successful
reports above establish completion; prior phase hardware/performance limits remain.

The [final controls report](controls-acceptance.md) includes adaptive resolution,
readable world labels, the passing 20-player timing gate and the remaining
hardware-access constraint.
