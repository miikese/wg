# Browser play

Open `/play` on the running gateway. **Play as guest** enters town without asking
for an email, password or character name. Guest access ends on reload/logout;
choose a regular account to keep recoverable progress.

- Phone: left thumbstick moves, dragging the world looks around, +/− zooms.
  **Use** opens a nearby home/outfit point or interacts with a mission checkpoint;
  it becomes **Ready** in the lobby. The top buttons open missions, friends and help.
  Portrait and landscape layouts keep the existing 3D city. Leave quality on Low.
- Controller in a compatible browser: left stick moves, right stick looks,
  triggers zoom; A/Cross uses or confirms, B/Circle closes, X/Square uses Home,
  Y/Triangle opens Missions. D-pad navigates menus. LB/L1 revives, RB/R1 pings,
  View switches camera, Menu opens help, left-stick click waves.
  Press a controller button, then release controls to neutral to connect.
- Keyboard: WASD/arrows move; H home, E outfit/interact, M missions, F friends,
  V camera, B wave. Drag to orbit and scroll to zoom.

Use HTTPS when accessing the gateway from a phone or console browser. Browser
WebGL and a standard-mapped Gamepad API are required for controller play. Native
PlayStation/Xbox packages are outside this browser phase. Tests and device limits
are recorded in [mobile acceptance](phase11-mobile-test.md).
# Browser building phases

Phase 11f adds five shared enterable hub buildings. Tests, locations and controls
are in [phase11f-test.md](phase11f-test.md). Building content is under
`content/buildings/`; browser assets must be rebuilt into the gateway after edits.
