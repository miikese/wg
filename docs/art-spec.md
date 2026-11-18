# Character art specification

The browser's original cartoon designs use a large head (about 40% of the 2.5-unit body), chunky torso, short arms/legs and broad feet. The procedural bear is round with a biscuit snout, the fox has five-sided ears and a cream tail tip, and the cat uses violet fur and a long tapered tail. Designs do not imitate an existing character franchise.

Named rig parts are `head`, `torso`, `arm_left`, `arm_right`, `leg_left`, `leg_right`, `foot_left` and `foot_right`. Characters face local -Z; ground is Y=0. Eyes blink independently of speed, brows lift during the B-key wave, and idle breathing, speed-based walk/run, shortest-arc turns and start/stop hops share one update clock. Wave is a local visual emote and adds no protocol command.

Each equipped slot resolves its server-issued `asset_key` and rarity against public visual metadata in `web/play/catalog.js`, copied from `content/items.json`. Owned wardrobe replies override the copied metadata. Keep that visual snapshot synchronized when the server catalog changes. It grants no items or rarity permissions. Unknown assets use a stable saturated palette and generic shapes. Common/uncommon have no extra effect; rare adds a blue rim, epic purple, legendary gold motes and mythic a pulsing red aura. Mythic rendering supports future metadata; the current server catalog contains no mythic items.

Current full-skin keys map town resident to bear, courier to fox, infiltrator/neon phantom to cat, and other full skins to bear. New keys containing bear/fox/cat can select those original procedural mascots without binary art.

## Optional GLB files

Place files at `server/internal/launcher/web/play/assets/characters/<asset_key>.glb`, retaining the complete asset-key hierarchy. Example: `assets/characters/wardrobe/full_skin/courier.glb`. The gateway serves it as `/play/assets/assets/characters/wardrobe/full_skin/courier.glb` through its existing embedded asset tree. Asset keys allow only nonempty ASCII letters, digits, underscores and hyphens in each slash-separated component; traversal, URLs, extensions and query strings are rejected.

All files must be self-contained GLB 2.0, with embedded textures/buffers and named animation clips `idle`, `walk`, `run` (lowercase recommended). No CDN, external texture, decoder or compression extension is required. Three.js GLTFLoader, SkeletonUtils and BufferGeometryUtils are vendored locally from the same installed 0.160.1 package under its existing MIT license. Missing, malformed, unsupported, over-budget or incomplete assets fall back to the procedural design.

Use fewer than 6,000 rendered triangles per character, including clothing, outline and rarity effects. Procedural meshes use a dark back-face shell scaled slightly outward; count those triangles too. Exported full-body GLBs should include their own outline geometry within the same budget. Full-skin GLBs replace the procedural body and use Y-up, local -Z forward, with a height normalized to 2.6 units. Slot GLBs replace the corresponding wardrobe attachment at its named mount; author head pieces relative to the head centre and other garments relative to the torso. Their added triangles must keep the entire character below 6,000. An optional `wave` clip is used when present; otherwise the named right arm is posed, with a procedural wave fallback for imported rigs that omit that arm. Skinned instances clone skeletons and own animation mixers while sharing immutable GPU resources.

The wardrobe panel renders the server-confirmed current outfit in a live rotating WebGL preview. Equip/unequip and presets rebuild the preview after acknowledgment. Closing/replacing the panel or logging out releases the preview renderer and rig. World avatars reuse primitive geometry/materials, remove departed rigs, and dispose asset/animation resources when the world renderer ends.

## Testing

Run `make browser-test` and `node server/internal/launcher/web/play/tests/characters.test.mjs`. Start `make dev`, open `/play`, create two accounts, move to see idle/walk/run and smooth turning, press B to wave, and open E at your home mirror or clothing store. Equip starter slots and save/load presets while the preview rotates. Rare/epic/legendary rewards use the same server-owned inventory flow. Use the local art acceptance page described in `docs/phase11c-test.md` to inspect all rarities, mascots, animations and GLB replacement without granting gameplay items.
