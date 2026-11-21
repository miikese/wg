Project Mission is an online, open-world, mission-based multiplayer game.

VISION
- Players roam a persistent open world freely (hub town + mission zones) with a server-driven day/night cycle.
- Missions: solo, partner (2 players), and large group operations (8-20 players).
- Customization: clothes and skins by slot. Outfits are changed at HOUSES (private homes) and clothing stores.
- Social: friends, parties, text chat, and "Families" (player crews with a shared base).

TECH STACK
- Server: Go 1.22+, coder/websocket, PostgreSQL (pgx + golang-migrate), Redis, slog logging, Docker Compose.
- Client: Godot 4 (GDScript), stylized low-poly 3D.

REPO LAYOUT
  server/cmd/gateway   server/cmd/bot (load-test bot client)
  server/internal/{auth,world,houses,wardrobe,missions,social,stor  e,protocol}
  client/ (Godot project)
  content/ (items.json, missions/*.json, houses/*.json)
  deploy/   docs/

RULES
1. The server is authoritative. Clients send inputs only. Never trust client positions, inventory, or rewards.
2. The network protocol is versioned and documented in docs/protocol.md. Update it with every message change.
3. Content is data-driven (JSON in /content), never hardcoded.
4. Every phase ships with unit/integration tests, README updates, and small conventional commits.
5. Config through environment variables. Never commit secrets.
6. Code quality: gofmt, vet, lint clean, context cancellation, graceful shutdown, structured logs, no global mutable state.
7. Make sensible decisions yourself and record consequential ones in docs/decisions.md.
8. Do not modify files unrelated to the current phase.

## Working rules (to save limits)
- Run only the tests for packages and files you changed. Run the full Go, race and browser suites only when I ask, or once at the very end of a phase.
- Keep command output short (tail, grep). Do not print large files.
- After each milestone: commit and add one line to docs/progress.md so a fresh session can resume cheaply.
- Do not re-audit earlier phases; start from git status and git diff --stat.
