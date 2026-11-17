# Project Mission progress

Last updated: 2026-11-17

| Phase | Status | Summary |
| --- | --- | --- |
| Phase 0 — Foundation | done | Docker-free development and tests, gateway health/status APIs, embedded launcher, CI, containers, and documentation complete. |
| Phase 1 — Accounts | in progress | Implementing account/session migrations, Argon2id hashing, JWT authentication, rate-limited REST endpoints, and character creation. |
| Phase 2 — Realtime world and day/night | not started | — |
| Phase 3 — Wardrobe and skins | not started | — |
| Phase 4 — Houses | not started | — |
| Phase 5 — Mission engine | not started | — |
| Phase 6 — Night Delivery | not started | — |
| Phase 7 — Operation Blackout | not started | — |
| Phase 8 — Social systems | not started | — |
| Phase 9 — Godot 4 client | not started | — |
| Phase 10 — Hardening and launch | not started | — |

## Notes

- The repository was empty at initial inspection; there was no existing implementation to preserve or reconcile.
- Resume by starting the first phase not marked `done`, after reading `AGENTS.md` and `docs/phases.md`.
- Phase 0 milestone: Step 0 is committed at `ab84276`; Go 1.22.2 is installed. This machine has no sudo or Docker access; `golangci-lint` and Godot are not installed locally.
- Phase 0 requirements updated for this machine: development and tests are Docker-independent, with embedded PostgreSQL/Redis, a shared test harness, and an embedded launcher/status API required before completion.
- Recovered the interrupted Phase 0 scaffold: configuration, logging, graceful shutdown, PostgreSQL/Redis clients, health/readiness routes, Compose/Docker assets, CI, migrations, and baseline tests are present; `go test ./...` passes with a writable Go cache.
- Phase 0 scaffold recovered from the interrupted session: the Go gateway, configuration, health probes, graceful shutdown, containers, CI, migrations, and initial tests pass with `make test`; embedded development dependencies and the launcher/status work remain.
- Phase 0 embedded development milestone: `make up` falls back cleanly without Docker, `make dev` starts PostgreSQL 16 and Redis on ports 5432/6379 beneath `.devdata/`, and `/readyz` was verified at HTTP 200. The shared `server/internal/testutil` harness is in place.
- Phase 0 verification milestone: the shared test harness now reuses the embedded PostgreSQL archive cache and an integration test exercises both PostgreSQL and Redis through the real store health checks; Docker daemon access is also included in the `make up` fallback check.
- Phase 0 complete: `go vet ./...` and `go test ./...` pass; a fresh `make dev` run returned HTTP 200 from `/readyz` with PostgreSQL and Redis both `ok`, then shut down cleanly.
- Phase 1 started from clean commit `b6e36b4`; baseline `make test` passes. Work stays within the account phase and uses the shared Docker-free test harness.
