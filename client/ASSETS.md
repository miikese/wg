# Project Mission client assets

The default operator uses the original skinned Outrider GLB. Legacy catalog scenes and neutral fallbacks remain supported; decoration and animation tuning come from `content/client_hub.json`. They are copied into `client/data` by `python3 client/tools/sync_content.py`; edit their source JSON, then regenerate. World bounds, speeds, store positions, house layouts, and cosmetic IDs also come from server content. Mission geometry comes from authenticated board/state responses.

For real cosmetics, add a Godot scene at `client/assets/<asset_key>.tscn`, for example `client/assets/wardrobe/head/canvas_cap.tscn`. Catalog keys must exist in `content/items.json`. The rig resolves only matching catalog slot/key pairs and falls back to a colored primitive when no scene exists. Unknown server keys render a neutral placeholder. No player text or unknown key is used as an arbitrary resource path.

The modular rig has a Skeleton3D root and BoneAttachment3D anchors named `head`, `top`, `bottom`, `shoes`, `accessory`, and `full_skin`. Placeholder attachments have identity rest transforms. Author cosmetics in model coordinates: feet at y=0, head around y=1.73, forward toward negative z, and one Godot unit per metre. Full skins replace the base and every clothing slot. Imported scenes can include their own Skeleton3D and animations; keep the outer slot transform compatible. Use low-poly meshes and embedded or repository-local materials/textures, with no external runtime downloads.

House replacements belong under `client/assets/houses/<layout_id>.tscn`; hub buildings and scenery can be added under `client/assets/world/`. Until a layout scene is integrated, the client draws floor, door, mirror, and markers from authoritative geometry. Keep visual obstacles consistent with server collision before adding collision shapes. Artwork does not authorize movement, outfit access, objectives, or rewards.

Keep source files and licenses beside imported assets. Godot's `.godot` import cache and exported builds are ignored. Phase 10 owns release exports; Phase 9 targets native desktop because the current WebSocket protocol requires bearer upgrade headers.

Keep `client/data` for generated JSON only; synchronization removes obsolete copies and checks every included source. Deploy the client and gateway with matching content, then regenerate/export when changing server geometry or cosmetics. Authenticated mission board definitions replace bundled graph copies at runtime.

## Original Outrider operator

`assets/operators/outrider.glb` and the browser copy are identical, self-contained
original Project Mission artwork. Rebuild with `python3 tools/build_operator.py`.
The source defines contour anatomy, sixteen skin joints, twenty-nine animation
clips, tactical equipment, embedded camouflage and PBR materials. No downloaded
character, commercial shooter asset or proprietary reference artwork is bundled.
The asset is a 5,908-triangle stylized operator; production facial art, IK and
motion-capture animation are still outstanding. See `docs/shooter-upgrade.md`.
