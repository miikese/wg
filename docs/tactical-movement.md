# Authoritative tactical locomotion

Godot 4.3/GDScript remains the primary native client, Three.js r160 the browser
playtest client, and the existing Go gateway the sole authoritative simulation.
Accounts, PostgreSQL records, rewards, social APIs and inventory schemas are unchanged.

## Rules

`content/world.json` and each mission zone declare `movement` tuning. One Go
integrator (`server/internal/locomotion/tactical.go`) serves the public world,
homes and solo/partner/group instances. Input arrives at 20 Hz independently of
render FPS. Legacy inputs without `movement` preserve their existing normalized
strength and zone-speed contract; new clients request a stance and optional action.

At the hub's 6 m/s base speed: run 4.8, walk 2.7, crouch 1.92, aim 2.88,
sprint 6 and tactical sprint 7.2 m/s. Acceleration is 32 m/s², braking 40 m/s²;
air control scales acceleration by 0.3. Diagonals are normalized before acceleration.
Stamina is 100, recovery 20/s, sprint drain 14/s and tactical drain 24/s.
Exhaustion temporarily limits held sprint to run until 25% stamina recovers.

A camera-relative dodge request supplies only a world-horizontal direction. The
server normalizes it and applies 10.2 m/s for 0.35 s (3.57 m without obstruction),
a 1.2 s cooldown and 24 stamina cost. It rejects airborne/cooldown/insufficient
stamina entry. The first pending request survives later held packets before a
simulation tick; packet floods cannot add simulation steps or queue extra actions.

Sprint/tactical sprint followed by a new crouch press starts a slide only when
speed has reached run speed, grounded, not aiming, sufficiently rested and off
cooldown. It starts at 8.1 m/s, brakes by 7 m/s² for 0.75 s, costs 15 stamina,
and has a 1.5 s cooldown. Continuing to hold crouch cannot repeat the slide.
Jumping cancels an active grounded evasion; existing jump validation/gravity remain.

The world's swept-circle collision subdivides the entire displacement and projects
velocity onto actual movement. Thin walls cannot be tunneled through and blocked
momentum is not stored. Mission content currently defines bounds only. Inputs
expire after 250 ms, canceling evasion and horizontal momentum.

## Clients and controls

Both clients predict the same fixed-step rules and reconcile velocity, mode,
stamina, cooldowns and remaining duration. These values are never submitted as
state. Native prediction now mirrors swept-circle world collision, including rotated
boxes, circles and door openings, using a cached content index. The server continues
to own physics; replicated actors and native camera physics do not override positions.

PC: WASD, Shift sprint, Z tactical sprint, Ctrl crouch/slide, Q/G left/right dodge,
X dodge in the held movement direction (forward when stationary), Space jump,
mouse fire/aim, R reload, 1–4 weapons and C perspective. E interaction and F social
are preserved. Native controller: left stick movement, right stick look, A jump,
left-stick click sprint, B crouch, LB directional dodge and triggers fire/aim.
Browser LB also retains the existing revive action in missions.

Native and browser touch movement, look and action contacts remain independent.
Added tactical-sprint and left/right dodge controls. Native and browser operator
animation selects slide/dodge from predicted or replicated state, including remote
players. Both use the same original GLB, now with 28 clips. Sprint widens FOV;
slide lowers camera height. Native HUD shows stamina and dodge recovery.

## Validation and limits

`make browser-test`, `make client-test` and focused Go tests verify six common
trajectory fixtures, sustained forward/release, diagonal reversal, sprint/slide,
aim and air restrictions, dodge, exhaustion/recovery and input expiry. Separate
tests reject forged state/directions, floods/replays and thin-wall traversal.
Native `tactical_live.gd` and browser `shooter-smoke.mjs` exercise the actual gateway.
Record final execution results in PROGRESS.md.

This stage does not add vertical world navigation, CharacterBody3D-owned authoritative
physics, mantle/climb, production IK, realistic production character art or
PvP/PvE damage. Crouch and prone still use the same horizontal collision radius;
passing under low ceilings requires a server height-aware collision extension.
Software-renderer
checks do not establish Android/Windows device FPS.

## Prone

`prone` is an authoritative stance alongside `run`/`walk`/`sprint`/`tactical`/
`crouch`. Zone content authors `prone` (speed relative to zone speed, default 0.22,
must not exceed `crouch`) and `prone_recovery` (seconds sprint is denied after
standing up, default 0.45). The server owns entry, exit, posture and the
`stance_recovery` window; clients send only the stance. Prone publishes its own
`mode` so both clients can pose the operator flat instead of lowering a standing
mesh, uses a low yaw-elongated head/body/limb hitbox and a 0.36 m eye height, and
is rejected while airborne unless the player was already prone.

Legacy movement above the authored run speed also consumes sprint stamina and
falls back to run on exhaustion. Omitting the new intent cannot bypass stamina.

Home portals cancel momentum while retaining stamina and cooldowns; changing rooms
cannot refund an action. A new session/mission starts with ephemeral fresh state.
The native client loads the existing authenticated `/api/v1/play/content` metadata
before joining, so prediction includes the server-expanded building/furniture
colliders rather than only the bundled raw world JSON.
