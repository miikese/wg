# Phase 11c acceptance

Ten Node rig/GLB cases pass: named chunky parts and back-face outlines, all catalog rarities plus future mythic metadata, speed/turn/hop/blink/wave, safe nested asset URLs, independent mixers/skeleton clones, binary GLB fetch caching/shared geometry and isolation from unrelated Three.js loading managers. Nine existing movement/clock cases and the added colour parsing case pass via `make browser-test`. App/renderer/character/loader syntax and targeted backend vet pass.

The actual gateway's full two-tab browser gameplay acceptance passes with the new characters: movement, private house/mirror, equip/unequip/presets and public appearance, social/chat, solo objective/reward/reconnect/cleanup and logout. Log: `.devdata/phase11c-full.log`.

The live art runner passes five original rigs, animated idle/walk/run/wave, blue/purple/gold/red rarity effects, the B key on a playable character, a rotating wardrobe preview, confirmed equip reconstruction and close/logout cleanup. Maximum gallery budget is 3,324 triangles per character, including back-face outlines and particles. Screenshots were inspected for visible faces, snouts, ears and outlines. Evidence: `.devdata/phase11c-art.log` and `.devdata/phase11-characters/report.json`, with idle, walk, run, wave and wardrobe-preview PNGs in that directory. These are visual/software-WebGL acceptance results, not a hardware frame-rate claim.

Run:

```sh
make browser-test
node server/internal/launcher/web/play/tests/characters.test.mjs
make dev
# In another terminal:
BROWSER_PLAY_URL=http://localhost:8080 node server/internal/launcher/web/play/tests/art-smoke.mjs
make browser-smoke
```

For manual art inspection, open `/play/assets/tests/characters.html`. For gameplay, open `/play`, use WASD/arrows and B, then H at the home door and E at the mirror. The wardrobe preview shows confirmed inventory; it does not unlock gallery outfits. Optional GLB naming/budgets are in `docs/art-spec.md`.

The final live art rerun additionally loads a self-contained textured binary GLB through the exact local asset hook and the existing gateway CSP, then passes wave, confirmed wardrobe preview and close/logout cleanup. Evidence: `.devdata/phase11c-final-art.log`; the art fixture GLB is a small generated test block, separate from the five original procedural designs. Data-image requests are embedded local bytes, not external assets. Preview disposal explicitly releases its private WebGL context while the world context remains reusable for re-entry.

The final regression cases verify empty-asset fallback, valid skeletal body normalization after cloning, and a named-arm wave applied after gait mixer evaluation so idle animation cannot overwrite it.
