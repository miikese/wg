# Movement and jump controls acceptance

Verified 2026-11-19 against a freshly built gateway with an isolated PostgreSQL
database and Redis listener. The production touch handler, embedded assets,
authoritative movement and two actual browser guests are exercised together.

Run against a development gateway:

```sh
BROWSER_PLAY_URL=http://127.0.0.1:8080 BROWSER_TEST_GPU=1 \
  BROWSER_TEST_REPORT=/tmp/mission-controls.json \
  BROWSER_TEST_SCREENSHOT=/tmp/mission-controls.png \
  node server/internal/launcher/web/play/tests/controls-acceptance.mjs
```

Omit `BROWSER_TEST_GPU` for software WebGL functional testing. The report records
the actual driver and `hardwareRenderer`; the flag alone does not prove hardware access. Repeated guest
runs consume the normal account creation quota; use an isolated development
gateway and test quota as described in [jumping-test.md](jumping-test.md).

The passing production-build run verifies:

- One uninterrupted WASD press keeps moving without operating-system key repeat;
  releasing it sends a stop. Separate unit checks cover a ten-second hold in each
  direction and recovery after delayed acknowledgments.
- Space, an actual phone touch, and controller R3 each cause an authoritative
  takeoff and landing that the second guest receives.
- A second finger presses Jump while the first holds the thumbstick. Movement
  remains active and the compatibility click does not repeat the jump.
- Holding Space through landing triggers only one jump. Typing in chat suppresses
  movement and jump inputs. Both clients report no JavaScript runtime errors.
- The 390 × 844 phone viewport contains a reachable Jump button.

The handler responds to touch/pen pointer-down because browsers can suppress
click generation during a multitouch gesture. Mouse clicks, keyboard activation
and assistive clicks retain their normal behavior.

All 134 browser unit cases pass, application/renderer syntax passes, and the Go
asset check serves `press-action.js` and `quality-budget.js` with JavaScript MIME. The complete Go, race,
lint and native evidence is in [jumping-test.md](jumping-test.md). Building entry,
windows and furniture acceptance is in [phase11f-test.md](phase11f-test.md) and
[phase11g-test.md](phase11g-test.md).

Final reports and reviewed images are preserved in the gitignored
`.devdata/controls-acceptance/` directory. `controls-final.json` and
`controls-final.log` pass all movement and multitouch checks against the final
adaptive build; `browser-unit-final.log` contains all 134 passing cases.
`interiors.json` verifies both mirrors, the briefing table and seating;
`seating.json` and `seating.png` verify the final readable labels and reconnect
cleanup. `group-summary.json` records the passing 20-player timing gate.

Low starts at ratio 1 and can reduce 3D resolution to 0.7, with a two-second
adjustment interval and slow recovery after ten seconds of stable rendering.
HUD text stays at its normal resolution. In the controlled Intel GPU probe,
ratio 0.7 improves 28.4 FPS to 29.8 FPS and lowers median draw CPU cost from
7.7 ms to 5.5 ms, with unchanged 136 draw calls and 14,374 triangles.

During final verification this session lost access to `/dev/dri/renderD128`;
its ACL now grants the login manager access instead of this user. Chrome falls
back to Mesa llvmpipe and the final report correctly records
`hardwareRenderer:false`. All functional checks still pass at the minimum
render scale. Sustained hardware 30 FPS verification requires desktop GPU access
to be restored; it is not claimed complete from the software-rendered run.

## Handling continuation, 2026-11-23

Actual browser movement after shader warmup covers run, Shift sprint, mouse
firing while moving, and aim while moving, with authoritative displacements
above one metre. The native actual main scene verifies the same sprint/fire
input path and release. Touch sprint now toggles on tap and preserves held fire.
Accepted damage appears at the reticle and incoming damage flashes the screen;
the native two-client live combat check verifies the 25 BODY feedback.
