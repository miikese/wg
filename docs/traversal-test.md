# Window vaulting and obstacle mantling — 2026-11-21

This stage continues the partial traversal edits. Go owns all movement and admission. Godot and the browser use the existing operator rig, accounts, world connection and inventory. It does not change earlier phases or claim the larger character/art upgrade is complete.

## Content and behavior

The selected cafe rear window (`cafe:window:2:0`, reverse `:1`) is explicitly open, with 0.95 m sill, 1.6 m opening width and local inside/outside landings. Other windows remain closed and solid. `crate_0` at (-10, -10) provides a low obstacle mantle across it; `traversal_platform` at (8, -8) provides a 1.2 m raised landing. Height/depth and capsule-safe landings are validated at content load. Window width must be at least 0.8 m and twice player radius; sill must be 0.6–1.2 m.

Send a target-only `traverse` request. The server checks membership, ground contact, cooldown, facing, approach, <=1.6 m midpoint proximity, swept path and standing clearance. Vaults last 0.9 s; mantles 0.7 s. Lift/cross/lower segments advance at constant speed within each segment, at 20 Hz. Incoming movement/jump/dodge commands are acknowledged but ignored during the action. Positions and `vault`/`mantle` poses publish each tick. Disconnect and zone transfer cancel traversal. A blocked immutable route reverses gradually instead of jumping back to its origin.

Both clients detect the same targets, show `VAULT - PRESS SPACE` or `MANTLE - PRESS SPACE`, and repurpose the touch Jump button. Other Space presses retain jumping. The two original GLB traversal clips are sampled at replicated progress in both clients. Traversal temporarily uses the third-person camera and a compact focus height, restoring the selected perspective afterward. Camera collision and closed glass are retained. Raised landings support standing, jumping and walking off the edge; support remains until the player radius clears the platform.

## Scoped verification

Run only:

```sh
go test ./server/internal/world ./server/internal/protocol ./server/internal/launcher
node --test server/internal/launcher/web/play/tests/traversal.test.mjs server/internal/launcher/web/play/tests/jump.test.mjs server/internal/launcher/web/play/tests/buildings.test.mjs server/internal/launcher/web/play/tests/shooter.test.mjs
```

The three Go packages pass. Unit tests cover valid vault, closed/narrow/high-sill windows, blocked landing, excessive distance, incorrect facing, airborne/unknown targets, sequence flooding, ignored inputs, per-tick observer poses, interruption/transfer, supported mantle landing, subsequent jumping and walking off a crate. Protocol tests reject extra endpoints/durations, null/missing IDs and traversal inside movement messages. Targeted Node checks cover detection, route prediction, closed glass, existing jump/camera behavior, imported clip selection and the raised-edge regression. Scoped Go vet passes. Direct loading of the ten changed Godot scripts passes parsing; no full native suite or physical-device acceptance was run. A broad editor import attempt timed out; it is not acceptance evidence.

The connected browser check is `server/internal/launcher/web/play/tests/traversal-smoke.mjs`. It uses two real browser pages and the actual game connection, with legitimate movement inputs to navigate to the test targets, real Space/touch activation, and observer/landing assertions. Its separate test gateway/database/Redis do not disturb the existing development service. Results are stored locally in `.devdata/traversal-browser/acceptance.json`. The first connected run found the raised-edge support bug; the implementation and Go/Node regression tests now retain support until the radius clears the edge.

## Browser checklist

1. Restart the development gateway with the current code (`make dev` if using embedded dependencies), then visit `http://localhost:8080/play`. Existing running binaries need restarting to serve the new embedded client.
2. Enter with a guest or account. From spawn, find the crate platform at world (8, -8). Approach from its south side, near (8, -6.1), facing toward it. Wait for `MANTLE - PRESS SPACE`, then tap Space. The operator climbs onto the crate; walk off and jump to verify the landing is usable.
3. Find Sunbeam Cafe north of spawn. Approach its marked northwest rear window from approximately (-11.35, -32.45), facing into the cafe. Tap Space when `VAULT - PRESS SPACE` appears. You should land inside near (-11.16, -30.86). Face outward at the same window to vault back.
4. Enable touch controls or use a touch browser. Repeat using the Jump button, which now reads VAULT/MANTLE near valid targets. Hold movement while traversing; it must not redirect or speed up the path.
5. Use another guest/account in a second tab. Both players should see the same traversal and landing. Other closed windows must offer no traversal prompt and remain solid. Move away from a target or face away: the prompt disappears. Disconnect/reconnect or transfer home: no traversal pose should remain.

Full Go/race/browser suites and earlier-phase re-audits were intentionally not run for this request. Native graphical/device playback remains a manual check; scripts, shared content, clip assets and protocol integration are present.
