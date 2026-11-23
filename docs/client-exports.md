# Godot native export notes

Use Godot 4.3 stable with its matching export templates, the compatibility renderer
in `client/project.godot`, and synchronized JSON (`python3 client/tools/sync_content.py
--check`). Export artifacts belong in gitignored `.devdata/exports/`. Slot assets and
import paths are described in [client/ASSETS.md](../client/ASSETS.md).

## Android (native playable client)

Install the matching Android export templates, JDK 17 and Android SDK/build-tools
supported by Godot 4.3. Configure SDK/JDK paths in Editor Settings, use the tracked `Android`
preset in `client/export_presets.cfg` (arm64, Internet permission, immersive landscape).
The tracked `Windows` preset exports x86_64 with an embedded PCK. Keep release keystores/passwords outside the repo;
use environment/secure editor settings for signing and record an independent recovery
copy of the keystore. Custom Gradle build is optional unless a plugin requires it.

```sh
mkdir -p .devdata/exports
godot --headless --path client --export-debug Android ../.devdata/exports/mission.apk
# After configuring secure release signing in the export preset:
godot --headless --path client --export-release Android ../.devdata/exports/mission.aab
```

Set the gateway URL in the account screen to `https://game.example.com`. Native
WebSocketPeer sends the Authorization upgrade header and converts HTTPS to WSS;
use trusted CA certificates and never bypass TLS verification. A physical device's
`localhost` is the device; the Android emulator can reach a development host via
`10.0.2.2`, but release builds should use HTTPS. Android may deny cleartext HTTP;
prefer local TLS instead of weakening release network policy.

Test install, login/refresh/reconnect after backgrounding, two-player visibility,
house/wardrobe, missions, chat focus and performance on physical devices. Native gameplay now includes independent touch movement/look/fire/aim, sprint,
tactical sprint, crouch/slide, dodge, jump and reload. Account/menu navigation and
store requirements still need device acceptance before a public mobile release.
This machine's native Godot checks do not constitute Android-device/store acceptance.

## Godot web (export build only; handshake adaptation pending)

Add a `Web` preset using Godot 4.3 matching templates. Prefer the non-threaded
compatibility export for broader hosting; threaded exports need a secure context
and cross-origin isolation (COOP `same-origin`, COEP `require-corp`) on all resources.

```sh
mkdir -p .devdata/exports/web
godot --headless --path client --export-release Web ../.devdata/exports/web/index.html
```

Create the output directory first and host the HTML/JS/WASM/PCK over HTTPS with
correct MIME types, especially `application/wasm`; use versioned asset filenames or
explicit cache invalidation. Test WebGL 2 support and mobile memory limits. Same-origin
hosting avoids HTTP CORS requirements; the server intentionally enables no general CORS.

**The current Godot web export still needs handshake adaptation:** browser APIs cannot
set the native client's bearer Authorization upgrade header. Phase 11 adds a playable
embedded HTML client at `/play` and an access-token subprotocol handshake documented
in [protocol.md](protocol.md#browser-playtest-phase-11-additive-version-1). The gateway
selects only `mission.v1`, requires a matching browser Origin and rejects URL tokens.
The existing Godot NetClient still uses native headers; adapting its web export is
separate work. Use `/play` for browser playtests without export templates or downloads.

## Reproducible Windows and Android build

```sh
python3 client/tools/build_native.py Windows
JAVA_HOME=/path/to/jdk17 ANDROID_HOME=/path/to/android-sdk \
  python3 client/tools/build_native.py Android
```

The script uses the actual Godot/GDScript project, verifies synchronized JSON,
keeps tool settings and the public debug-signing keystore under ignored `.devdata`,
and writes `.devdata/exports/windows/ProjectMission.exe` and
`.devdata/exports/android/ProjectMission-debug.apk`. Matching official Godot 4.3
export templates must be installed in the tool's configured XDG data directory.
For Android non-Gradle export, provide SDK build-tools 34.0.0 and platform-tools.
The debug APK uses a local Android debug key; it is not a store release. The
Windows release export is unsigned. No private release key or credentials are tracked.

Godot remains the primary native engine. Browser playtesting continues to use the
existing Three.js `/play` client and the same authoritative Go backend.


## Current Ranger/firearm packages — 2026-11-23

Built from the updated Godot project into a new directory; earlier exports are
preserved:

- `.devdata/exports/realism-2026-11-23/windows/ProjectMission.exe` — x86_64 release,
  embedded PCK, 129,914,848 bytes.
- `.devdata/exports/realism-2026-11-23/android/ProjectMission-debug.apk` — arm64
  debug, 69,919,196 bytes; Android signature schemes v1/v2/v3 verified.

Includes the thirteen licensed firearm models, fitted Ranger, sprint/fire
controls, health/damage feedback, foot support and Urban Patrol combat mission.
Set the gateway URL on the login screen. The current development host serves
`http://127.0.0.1:8080/play`; another machine or phone needs a reachable gateway
address. Windows runtime and Android physical-device acceptance remain open;
no Android device is connected to this host. These are development packages.

## Current responsiveness packages — 2026-11-23

Includes the 60 Hz control/weapon sampling, bounded 20 Hz movement cadence,
collision-safe visual motion, immediate horizontal camera follow, native sky
update budget and independent 3D/HUD resolution scaling, alongside Ranger,
firearms, health feedback and Urban Patrol. Earlier packages are preserved.

- `.devdata/exports/responsiveness-2026-11-23/windows/ProjectMission.exe` — x86_64
  release with embedded PCK, 129,918,080 bytes; unsigned.
- `.devdata/exports/responsiveness-2026-11-23/android/ProjectMission-debug.apk` —
  arm64 debug, 69,923,614 bytes; signature schemes v1/v2/v3 verified.

Use the login screen to set a reachable gateway address. Native Linux and browser
connected gameplay checks pass; this host cannot access its GPU render device,
and software-rendering FPS remains low. These builds have not been executed on
Windows or a physical Android device.

## Current GPU performance packages — 2026-11-23

Fresh development exports preserve the earlier packages:

- `.devdata/exports/performance-2026-11-23/windows/ProjectMission.exe` — x86_64
  release with embedded PCK, 129,918,112 bytes; unsigned.
- `.devdata/exports/performance-2026-11-23/android/ProjectMission-debug.apk` —
  arm64 debug, 69,923,614 bytes; signature schemes v1/v2/v3 verified.

Includes the current controls, health/combat handling and native resolution policy
that preserves full image detail above the 30 FPS gameplay floor. Actual Linux
Intel GPU acceptance passes at full resolution; browser GPU acceptance passes in
Low. See [performance measurements](performance-acceptance.md). Windows execution
and physical Android FPS/input acceptance remain unmeasured on this host.

### Health and shooting builds — 2026-11-23

The health milestone `7f24856` is available in these refreshed development builds:

- `.devdata/exports/combat-health-2026-11-23/windows/ProjectMission.exe` —
  x86_64 Windows PE, 129,914,800 bytes.
- `.devdata/exports/combat-health-2026-11-23/android/ProjectMission-debug.apk` —
  arm64 debug, 69,919,196 bytes; Android v1/v2/v3 signatures verified.

Windows SHA-256: `85eb4d806659440ec32c4e4f1355ab6471fca3097d74afbf7c82ac3198fc2646`.
Android SHA-256: `5de3eeca836d88a1be80301fff529451a75d8b8e7728be159f23f9f86860434d`.

Both builds contain native startup warming, visible recent HP loss, health bars
clear of chat, full-body shooting direction and death/respawn presentation.
They were built before the subsequent workspace input-cadence/quality edits.
Hardware acceptance and production signing remain open; earlier builds remain.
