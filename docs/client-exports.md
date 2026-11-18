# Godot Android and web export notes

Use Godot 4.3 stable with its matching export templates, the compatibility renderer
in `client/project.godot`, and synchronized JSON (`python3 client/tools/sync_content.py
--check`). Export artifacts belong in gitignored `.devdata/exports/`. Slot assets and
import paths are described in [client/ASSETS.md](../client/ASSETS.md).

## Android (native playable client)

Install the matching Android export templates, JDK 17 and Android SDK/build-tools
supported by Godot 4.3. Configure SDK/JDK paths in Editor Settings, add an Android
export preset named `Android`, choose a unique package ID, portrait/landscape policy
(the current controls are desktop keyboard/mouse), supported ABIs (arm64 recommended),
and enable INTERNET permission. Keep release keystores/passwords outside the repo;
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
house/wardrobe, missions, chat focus and performance on physical devices. Current
desktop controls need a keyboard/mouse; touch navigation/action UI and store-specific
requirements need separate acceptance before advertising a touch-only mobile release.
This machine's native Godot checks do not constitute Android-device/store acceptance.

## Web (export build only; gameplay authentication unsupported)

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

**The current web export cannot log in to gameplay:** browser WebSocket APIs cannot
set the native client's bearer Authorization upgrade header. The gateway rejects
tokens in URLs, and browser Godot cannot use the native handshake headers. Do not
work around this by embedding tokens in URLs, assets or local storage, weakening
origin checks, or disabling authentication. A future versioned browser session design
could use a same-origin secure HttpOnly cookie plus explicit origin/CSRF policy or
a one-use short-lived upgrade ticket; it requires separate implementation and security
tests. Static web export/hosting notes do not claim browser multiplayer acceptance.
