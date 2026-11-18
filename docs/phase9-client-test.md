# Phase 9 client acceptance

Phase 9 was tested on 2026-11-17 using native Godot 4.3 (`77dcf97d8`), OpenGL compatibility rendering with Mesa llvmpipe, and the current Go gateway with embedded PostgreSQL 16/Redis. Neither sudo nor Docker was needed. The Godot archive is pinned by SHA-256 `7de56444b130b10af84d19c7e0cf63cf9e9937ee4ba94364c3b7dd114253ca21` in client CI. Runtime binaries, logs, and screenshots are ignored under `.devdata`.

## Reproduce

Install Godot 4.3+ and `gdtoolkit==4.3.3`, or set `GODOT` to an existing native engine binary. From the repository root:

```sh
make client-lint
make client-test
make client-live-test
make test
make lint
```

The Python tools direct Godot/gdtoolkit caches and user data into `.devdata`, without changing HOME. Content copies are checked against `/content`, including removal detection. `make client-test` imports every script, runs five headless logic checks, starts the main scene, and uses a display for three graphical checks. Without a display, rendering checks are reported as unavailable; use the manual steps below. On a Linux CI runner, `xvfb-run -a make client-test` supplies the display.

`make client-live-test` builds and owns a development gateway on `127.0.0.1:18089` with its embedded dependencies on 5432/6379 and a 20-second clock. These ports must be free. It creates development test accounts in `.devdata`'s database. It runs five native network checks and, when a display exists, two independent graphical main-scene processes. It stops only its owned processes and shuts down the gateway/dependencies in a `finally` block, including failures. JSON coordination files contain public IDs and are deleted after the pair test. No token/password persistence is added to the game client.

## Observed results

| Check | Result |
| --- | --- |
| Accounts | Native register/login, owned character creation/listing, serialized refresh, bearer WebSocket join, and logout pass. |
| World | Two native connections see each other, authoritative movement is acknowledged and visible remotely, and repeated clock observations stay aligned. |
| Prediction | Normalized speed/bounds, bounded pending input, acknowledgment replay, stale frames, instance transfer sequence handling, and stale remote interpolation pass. |
| Appearance | Six slot anchors and full-skin replacement render; isolated live preview leaves the confirmed outfit unchanged until equip. |
| Houses/wardrobe | Hub equip is denied; home mirror equip/unequip/preset persistence works; the observer sees the returned outfit and receives no inventory. Invitations, guest entry, and owner kick pass. |
| Missions | Authenticated board/start/ready/objectives complete a solo run; disconnect/reconnect preserves the run/objective/sequence; XP/coins match the committed reward; cleanup returns to hub. |
| Social | Distinct player/character IDs, friend request/accept/remove, Redis presence, party create/invite/accept/leave, literal party text, and whisper delivery pass. |
| Graphical screens | Actual login/main scene, hub/camera/actors, day/night sun/sky/ambient/window emission, six-slot preview, mission HUD/markers, board controls, chat, and social ID validation pass. |
| Two independent games | Both processes register/create/join through the client. Owner equips via the mirror inventory/button; observer sees the outfit outside. Owner uses board Start and HUD Ready, and the observer remains outside the private mission. Leave/cleanup/logouts pass. |

The successful two-process run is recorded in `.devdata/phase9-step6-live.log` and `.devdata/phase9-pair-{A,B}.log`. Final suite/lint evidence is noted in `docs/progress.md`. Screenshots are in `.devdata/godot/user/godot/app_userdata/Project Mission/`, including `phase9-pair-{mirror,observer,mission}.png`, `phase9-{login,mission,wardrobe,hub,night}.png`. Screenshots were inspected for layout/readability. Mesa warns that V-Sync cannot be changed; it reports no script/rendering errors in the passing runs.

The protocol acknowledges a held direction, so client prediction is approximate under network jitter and always corrects from server positions. Inputs may race the server's reward-settlement freeze; mission acceptance permits only `mission_state` within 500 ms of the same run's committed success. Errors during earlier gameplay, other error codes, missing progress/rewards, disconnects outside the deliberate reconnect, and cleanup failures still fail acceptance. Client prediction stops after all objectives complete.

The tests exposed and corrected empty HTTP-204 parsing, a scene/autoload dependency, missing invitation state, chat-footer layout, and a formatter-produced lambda parse error. The headless dummy renderer cannot validate mesh materials reliably; geometry uses actual OpenGL checks. No failed attempt is completion evidence.

## Manual two-window checklist

Use this on a machine without automated rendering, or to check mouse/keyboard feel with real assets:

1. Run `WORLD_DAY_LENGTH=20s AUTH_RATE_LIMIT=1000 make dev`. Open `client/project.godot` in Godot 4.3+ and launch two native game windows.
2. Register/log in with different accounts and create different characters. Both should spawn in hub; walk with WASD and see the other actor move. Hold right mouse to orbit and scroll to zoom. Typing or opening panels stops movement inputs.
3. Watch a complete server day/night cycle: sun/sky/ambient change and windows glow at night in both games.
4. At the labelled home door, press H. Near the mirror, press E. Select an owned item, inspect its rotating preview, then Equip selected. Save a preset, unequip the slot, and load the preset. Close with Esc and press H near the exit. The other client should see the new outfit. Attempting equip away from mirror/store must fail without changing the outfit.
5. Open Friends / party with F. Exchange **social IDs**, request/accept friendship, create/invite/accept a party, and send party chat. Use character IDs for home/mission invites. Try a whisper; text such as `[b]hello[/b]` should display literally. Home / visits should allow an invited visit and owner kick.
6. Open Missions with M or its toolbar button. Start First Delivery and press Ready. Move to the available parcel marker and use E, deliver at the next marker, then return to dispatch. The HUD should show objectives, countdown, success, and awarded rewards. Leave mission should return to hub. Disconnect/reconnect during running should resume within the content grace period.
7. At server night, queue Night Delivery or invite/accept a partner via the board. Both humans press Ready; alone, the server supplies an NPC after 30 seconds. HUD partner distance/downed state, R revive, and P ping should follow server positions. For group UI, create 8–20 slots and share its run ID; all players press Ready, and squad/district/objective progress must use the board graph.
8. Log out both clients. Their actors and presence should disappear, and the client must return to login without retaining credentials.

Art import paths, slot anchors, and authoritative geometry constraints are in [`client/ASSETS.md`](../client/ASSETS.md). Browser authentication and release export/deployment work remain Phase 10; Phase 9 uses the existing native bearer-header contract without changing any protocol message.
