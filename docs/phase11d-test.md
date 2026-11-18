# Phase 11d city acceptance

The production hub uses its authenticated `hub.buildings`, `hub.trees`, `hub.lamps` and mission-board placement, zone clothing-store circles and live house door layout. Decorative streets, crossings, street furniture, roofs and parked cars are deterministic additions; they grant no collision, entry or ownership. House/store/mission interactions retain their exact server-issued positions.

Three Node cases verify instanced budgets, immutable input/anchor positions, window/lamps phase changes and sky/fog/sun/moon/stars. The visual fixture contains 762 instances in four materials, renders seven/eight draw calls over day/night and 9,968 triangles including sky/orbs. Window grids have caps per building; no per-window or per-lamp lights, shadow maps or postprocessing are needed at Low. Low caps DPR to 1 and rendering to 30 FPS; the Celeron frame-rate target still depends on real hardware, player count and drivers. Software Chrome validation is not a Celeron benchmark.

Live art acceptance passes all four server-clock phase inputs and verifies changing gradient/fog colours, warm window emission at night, lamps at dusk and bounded draw calls/triangles. Day and night screenshots were visually inspected for streets, crossings, facades/windows/roofs, trees, lamps, benches/crates/fences, awning/kiosk/home rings and floating interaction labels. Evidence: `.devdata/phase11d-art.log` and `.devdata/phase11-city/report.json`, with dawn/day/dusk/night PNGs in that directory.

The full gameplay run observed daytime admission; partner/group night acceptance remains the earlier phase's evidence. Browser account setup retries shared authentication quotas within a bounded attempt count, using the server's retry delay. Keyboard acceptance continues to use Chrome's real input dispatch.

Run:

```sh
make browser-test
node server/internal/launcher/web/play/tests/characters.test.mjs
node server/internal/launcher/web/play/tests/city.test.mjs
make dev
# In another terminal:
ART_TEST_PHASE=city node server/internal/launcher/web/play/tests/art-smoke.mjs
make browser-smoke
```

Open `/play` in two accounts. Move with WASD/arrows, drag/scroll the camera, V for top-down, B to wave, M at the kiosk, H at your exact home door and E at the store/mirror. Select Low for the intended low-cost mode. `/play/assets/tests/city.html` is a deterministic visual fixture; gameplay uses live configured content. For a live clock test, start the gateway with `WORLD_DAY_LENGTH=20s` then run `BROWSER_TEST_MODE=clock make browser-smoke`. Use a normal-length admitted server night for the full partner/group flows, which should not race a 20-second test clock.

The live 20-second server-clock mode passes dawn/day/dusk/night UI phases and changing WebGL sky colours, responsive layout, account logout and re-entry in `.devdata/phase11d-clock.log`. Browser runs are sequential to avoid focus/DevTools contention on the shared development machine. Earlier startup/focus timeout attempts are not acceptance evidence.

The final combined two-tab gameplay run passes movement, home/wardrobe and public appearance, social/chat, solo mission objective/reward/reconnect/cleanup, responsive layout, logout and re-entry. The finished-build graphics mode passes orbit, movement, top-down, zoom, all quality caps, context loss/restoration and renderer re-entry. Evidence: `.devdata/phase11d-full-final.log` and `.devdata/phase11d-3d-final.log`. Targeted Go launcher/protocol/world tests and vet pass; the ten model, ten character and three city JavaScript cases pass. No downloads or backend/content edits were made for 11c/11d.
