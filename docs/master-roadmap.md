# Master development roadmap

Single source of truth for what is done. Check a box only after the work is
implemented **and** verified (tests or actual gameplay). Never re-audit checked
items; start each session from `git status`, `git log -5`, this file and the
tail of `docs/progress.md`.

Status legend: `[x]` verified done · `[~]` partially done / runtime-verified
but device gate open · `[ ]` not started.

## 0. Session / process

- [x] AGENTS.md, docs/progress.md, protocol docs maintained
- [x] docs/decisions.md records consequential decisions
- [x] docs/asset-manifest.md for third-party assets (license tracked)
- [~] docs/asset-needs.md exact specs for art code cannot produce (operator
      uniform/cap, weapon audio) — specs written, acquisition blocked on approval
- [ ] Physical Android/Windows device acceptance and release signing

## 1. Backend foundation (Go / PostgreSQL / Redis)

- [x] Auth, accounts, JWT, guest play
- [x] Authoritative world simulation (single goroutine, interest management)
- [x] PostgreSQL persistence + additive migrations, Redis integration
- [x] Structured logging, config via env, graceful shutdown
- [x] Versioned protocol documented in docs/protocol.md
- [x] Content-driven world/mission/item JSON validation
- [ ] Server-side lag compensation (hitscan rewind ≤ 200 ms)

## 2. Character model and animations

- [x] Warden operator GLB integrated (both clients), rig/winding verified
- [x] Basic locomotion set: idle/walk/run/sprint, crouch, jump/fall/land, slide, dodge
- [x] Vault/mantle traversal poses, hang/climb poses
- [x] Weapon equip/aim/fire upper-body presentation, reload timing
- [ ] Contemporary cap/uniform/vest operator replacement (asset blocked, see asset-needs)
- [ ] Tactical/prone animation polish, acceleration blending cleanup
- [ ] Terrain foot IK / true foot planting, slope alignment
- [ ] Weapon-specific reload / switch / inspection animations
- [ ] Dedicated death animation

## 3. Weapon system

- [x] 13 original textured/PBR GLB weapons across 7 classes
- [x] Server-authoritative fire rate, ammo, reserve, reload transfer, recoil timing
- [x] Shotgun pellet patterns (8 pellets, one cartridge)
- [x] Hit zones (head/body/limb), material penetration, glass destruction
- [x] Muzzle flash/light/smoke at baked `muzzle_socket` + shell casings from
      `ejection_port`, pooled and allocation-free in both clients
- [x] Weapon-specific handling feel tuning per class (data-driven spread/aim/switch/recoil profiles)
- [ ] More weapon variants per class (content expansion)

## 4. Gunsmith and loadouts

- [x] Optics 1×/2×/3×/4×/6×/8× + holographic with real magnification
- [x] Barrel/stock/magazine/ammunition attachments, compatibility validation
- [x] Server-derived stats, PostgreSQL persistent build slots, multi-slot loadouts
- [x] Both clients: inspect/apply/save/load, visible attachments, grip fitting
- [ ] Attachment visual variants per weapon family (art)

## 5. Multiplayer combat

- [x] Server-authoritative shooting, damage, death/respawn in live-fire arena
- [x] Headshots, body/limb multipliers, protection windows, spawn rules
- [x] Kill attribution internals (`kills` counter in private combat state)
- [ ] **Team Deathmatch match mode** (current milestone)
- [ ] Free-for-all mode
- [ ] Domination mode (capturable objectives)
- [ ] Kill feed UI
- [ ] Match scoreboard UI + results screen
- [ ] Lag compensation rewind
- [ ] Latency/packet-loss simulation in bot acceptance runs

## 6. Maps and environments

- [x] Hub town with roads, buildings, interiors, windows/doors, props
- [x] Climbable geometry (cafe roof, crates), window vaults
- [x] Live-fire arena bounds + spawns inside hub
- [x] Breakable glass with cracks/replication
- [ ] Larger dedicated mission/combat zones beyond hub bounds
- [ ] Vehicles, vegetation density, weather, day/night polish
- [ ] Destructible props beyond glass (wood/thin metal runtime verified only)

## 7. Game modes and match system

- [x] Practice range (shooting targets, private ammo/score)
- [x] Mission modes: solo, partner, group (server-scored, rewards)
- [ ] Team Deathmatch: creation/join, teams, countdown, spawns, score limit,
      kill feed, completion, results, statistics
- [ ] Free-for-all
- [ ] Domination
- [ ] Bot-driven acceptance test per mode (e.g. 8 bots finish TDM at score
      limit, server scoreboard verified) + latency/loss simulation

## 8. Lobby and social

- [x] Friends, requests, invitations, presence, chat channels
- [x] Parties for partner/group missions, private mission runs
- [x] Houses (private homes) with visitors/permissions
- [ ] Matchmaking queue and lobby management UI for match modes
- [ ] Match history and per-mode statistics persistence

## 9. Customization and progression

- [x] Wardrobe slots (head/top/bottom/shoes/accessory/full skin), recolor
- [x] Clothing stores + house outfit changes
- [x] Persistent inventory and owned items
- [ ] XP / ranks / achievements / reward unlocks (backend validation)
- [ ] Expanded inventory categories (face/hair/vest/glove/backpack)

## 10. UI and audio

- [x] Lobby, mode/mission selection board, profile, friends, wardrobe panels
- [x] Gunsmith/loadout panels, in-game HUD (health, ammo, notices, chat)
- [x] Damage feedback, low-health warnings, death/respawn feedback
- [ ] Match HUD (team scores, timer), kill feed, scoreboard (Tab), results screen
- [ ] Settings/graphics menus (quality presets exist; remap/menus incomplete)
- [ ] Original weapon/footstep/UI audio (asset needs doc; none integrated yet)
- [ ] Voice/chat infrastructure beyond text

## 11. Platform support

- [~] Android: multitouch controls, graphics presets — builds/signs, no device test
- [~] Windows: keyboard/mouse, settings — builds, no device test
- [x] Browser: Three.js client, responsive controls, asset budget admission
- [x] All three clients share the one Go backend
- [ ] Key remapping, draggable touch layouts

## 12. Security

- [x] Server-authoritative inputs, no client hits/damage/inventory trust
- [x] Strict JSON, origin checks, rate limiting, bounded buffers
- [x] Loadout/attachment compatibility validated server-side
- [ ] Explicit anti-cheat telemetry review for match modes

## 13. Performance

- [x] Browser Low preset measured ~28–30 FPS on Intel UHD 600 (recorded)
- [x] Native ~48–57 FPS measured on same hardware (recorded)
- [x] Draw-call/texture budgets, HUD/bone caching, phased frame caps
- [ ] Re-verify FPS after each visual milestone on real hardware

## 14. Assets and licensing

- [x] docs/asset-manifest.md lists integrated third-party assets + licenses
- [x] Fictional weapon names, original logos only
- [~] docs/art-bible.md art bible + asset list with triangle budgets (written
      2026-12-20, pending approval)
- [ ] Acquire/approve contemporary operator model (blocked: Sketchfab auth)
- [ ] Original SFX library (proposal → approval → integration)

## 15. Enemy AI (server-authoritative)

Design doc: `docs/ai-design.md`. Package skeleton: `server/internal/ai/`.
Implementation starts after approval, one step at a time with tests.

- [ ] Step 2: FSM with a standing dummy agent + debug transition log
- [ ] Step 3: Perception — vision cone, line of sight, hearing, memory, reaction
- [ ] Step 4: Navigation — grid, A*, cache, smoothing, stuck repath
- [ ] Step 5: Combat — cover, bursts, capped spread, reload, retreat
- [ ] Step 6: Squads — roles, 3-attacker cap, callout events
- [ ] Step 7: Spawner — waves/triggers JSON, types, despawn; migrate guards
- [ ] Perf gate: 30 agents < 10% of one core (benchmark) + debug dump endpoint
- [ ] Protocol: `entity.ai_state` / `entity.anim_hint` documented, clients render

## Session log

- 2026-12-13: roadmap created from upgrade-report/progress state; next
  milestone = Team Deathmatch match mode.
