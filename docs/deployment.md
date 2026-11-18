# Single-VPS deployment with Caddy and TLS

Use a Linux VPS with systemd, a DNS name pointing to it, and at least two vCPUs
and 2GiB RAM; measure your actual workload before admitting public players.
One gateway owns the world and recovers unfinished missions as failed on startup.
Use an operator with host administration rights for installation; local development
and tests still require neither sudo nor Docker.

1. Install supported PostgreSQL 16+, Redis 7+, Caddy 2 and CA certificates using
   the distributions' supported packages. Create a `mission` OS service user with
   no login shell. Create a PostgreSQL `mission` role/database, grant it ownership
   for migrations, and use SCRAM authentication. Bind PostgreSQL and Redis to
   loopback. Enable Redis protected mode and authentication. Use PostgreSQL TLS
   with `sslmode=verify-full` and trusted CA certificates if dependencies are remote;
   loopback connections may use `sslmode=disable` on this dedicated host.
2. Allow SSH and TCP 80/443 in the host/provider firewall; Caddy needs DNS and
   outbound HTTPS for ACME. Never expose 8080, 5432 or 6379. Restrict SSH access
   according to your host policy. Caddy issues/renews certificates automatically.
3. Build a versioned release on a Go 1.26.11+ build host, matching the VPS architecture:

   ```sh
   mkdir -p .devdata/release
   CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
     -ldflags='-s -w -X github.com/project-mission/project-mission/server/internal/buildinfo.Version=1.0.0' \
     -o .devdata/release/gateway ./server/cmd/gateway
   CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
     -o .devdata/release/migrate ./server/cmd/migrate
   cp -R content .devdata/release/content
   ```

   Copy the complete release into `/opt/project-mission/releases/<version>`, with
   root-owned executable/content files readable by `mission`. SQL migrations are
   embedded in the migration binary. Point `/opt/project-mission/current` to the
   release. Keep the previous release and database backup for recovery.
4. Copy [gateway.env.example](../deploy/gateway.env.example) to
   `/etc/project-mission/gateway.env` (root-owned mode 0600). Set an independently
   generated JWT key (`openssl rand -base64 48`), `DATABASE_URL` with an appropriately
   URL-encoded database password, and `REDIS_PASSWORD`. Never paste credentials into
   tickets, command logs or committed files. Preserve the signing key across restarts.
   Set `HTTP_ADDR=127.0.0.1:8080` and `TRUSTED_PROXY_CIDRS=127.0.0.1/32` exactly as
   shipped; changing proxy topology requires matching the actual direct peer IP.
5. Before service startup, run `/opt/project-mission/current/migrate` from a secure
   shell with `DATABASE_URL` exported from the protected environment file. The
   example file uses shell-compatible assignments; do not `source` an untrusted
   file. Migrations must complete before admitting clients. Copy the
   [service unit](../deploy/project-mission.service) to systemd, reload units, enable
   and start `project-mission`. Inspect `journalctl -u project-mission` and
   `curl --fail http://127.0.0.1:8080/readyz`. Startup failures must be fixed before
   opening the proxy. Graceful shutdown drains HTTP and WS before closing stores.
6. Set `MISSION_DOMAIN=game.example.com` in Caddy's systemd environment, copy the
   [Caddyfile](../deploy/Caddyfile) to `/etc/caddy/Caddyfile`, and run
   `caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile` with that
   environment. Reload Caddy. Confirm HTTPS launcher and native `wss://` login,
   two-client movement, home outfit change, and mission completion.

   Caddy overwrites `X-Forwarded-For` with the direct client's IP. The gateway
   rejects multiple/missing/invalid forwarded API addresses from a trusted peer and
   ignores headers from others. Never configure a universal trusted CIDR or put
   another CDN/proxy in front without reviewing this single-proxy assumption.
   Caddy handles WS upgrades automatically. Public `/metrics` and `/debug/*`
   return 404; test that they do. Readiness and metrics can be queried locally.

Docker Compose remains a **development** configuration with local credentials and
published dependency ports. Do not use it as a production deployment unchanged.
The gateway container is non-root and includes data-driven runtime content if you
choose an isolated container topology; apply the same private-network/secret rules.

For release updates, announce downtime, make and verify a backup, stop the gateway,
install the new release, run forward migrations, switch the symlink, and restart.
Clients reconnect with new server state; committed rewards remain. If an update
fails, stop admission and review schema compatibility before reverting the binary;
`migrate -down` is destructive and is not an automatic rollback procedure.

Configure local [metrics/logs](operations.md), [encrypted off-host backups and
restore drills](backups.md), and [native client exports](client-exports.md). This
repository supplies validated examples; actual DNS, ACME, firewall, service users,
mobile signing, and live VPS installation require an operator's environment.
