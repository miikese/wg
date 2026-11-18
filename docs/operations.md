# Metrics and structured logs

`GET /metrics` exposes a gateway-owned Prometheus registry in standard text format.
Go runtime/process collectors are included. Caddy denies the endpoint publicly;
scrape `127.0.0.1:8080` from the same host, or use an authenticated private monitoring
network. Never publish the gateway port just to make metrics reachable.

| Metric | Meaning |
| --- | --- |
| `mission_http_requests_total{route,status}` | Completed HTTP requests using registered ServeMux patterns; unknown paths share `unmatched`. Denials and recovered panics are counted. HTTP 101 is recorded after an upgraded session ends. |
| `mission_http_request_duration_seconds{route}` | Histogram for ordinary requests; WS sessions are excluded so long connections do not distort HTTP latency. |
| `mission_websocket_connections` / `_total` | Live upgraded sockets / all accepted upgrades. Admission reservations before the upgrade are not counted as players. |
| `mission_websocket_session_duration_seconds` | Duration of completed WS sessions. |
| `mission_websocket_messages_total{category}` | Validated incoming `input`, `social`, or `action` frames. |
| `mission_websocket_rejections_total{reason}` | `invalid_input`, `invalid_sequence`, `rate_limited`, `connection_limit`, or other `action` rejections. |
| `mission_world_ticks_total` | Completed world ticks; `rate(...[1m])` should approach 20/sec. Private mission ticks have independent bot-reported measurements. |
| `mission_world_tick_work_seconds` | Work duration histogram, excluding scheduling wait; compare to the 50ms fixed-step budget. |
| `mission_world_players` | Public world/home memberships sampled each tick; private missions are excluded. |
| `mission_dependency_up{dependency}` | PostgreSQL/Redis readiness at the latest scrape, 1 reachable or 0 unavailable. Probes use the configured readiness timeout. |
| `mission_postgres_connections` / `_acquired` | Local pool statistics without a database query. |

Labels never include raw URLs, query strings, player IDs, email, tokens, chat or
error text. Each gateway instance owns its registry; tests/gateways do not share
global metric state. Scrapes do not join the world or expose entity/mission data.

Use [prometheus.yml](../deploy/prometheus.yml) as a local Prometheus scrape example.
Useful starting alerts are dependency down for 30s, HTTP 5xx over 1% for five minutes,
growing 429/rejection rates, world tick rate under 19/sec for a minute, tick p99
above 50ms, sockets over 80% of `WS_MAX_CONNECTIONS`, and missing hourly backups.
For example:

```promql
rate(mission_world_ticks_total[1m])
histogram_quantile(0.99, sum by (le) (rate(mission_world_tick_work_seconds_bucket[5m])))
sum(rate(mission_http_requests_total{status=~"5.."}[5m]))
mission_dependency_up == 0
```

Tune thresholds after the [Phase 10 load run](phase10-load-test.md). Scraping adds
bounded dependency probes and collector work; the harness samples every five
seconds. `/readyz` checks dependencies independently of API budgets; `/healthz`
reports the process is alive. An HTTP 200 metrics response does not itself imply
healthy dependencies: inspect the dependency gauges.

The gateway emits JSON `slog` records with service/environment, level, timestamp,
message and structured fields. Request logs contain method, registered route,
status and duration, including WS 101 and panic recovery 500. Queries and unknown
paths are redacted. Dependency/mission/write/shutdown failures retain error fields;
player/run IDs may appear in these diagnostic logs, so restrict access and retention.
Account request bodies, Authorization headers, password, refresh/access token,
chat text and report reasons are never intentionally logged. Avoid forwarding
unredacted application data from another proxy or operator debug tool.

On a VPS use `journalctl -u project-mission -o cat` for raw JSON and configure
journald size/retention limits and an access-controlled collector. Caddy access
logging is intentionally not enabled by the example; if added, redact credentials
and queries there as well. `LOG_LEVEL=info` is appropriate for production; keep
debug sessions brief. Rotation/retention/off-host log collection are host operator
settings, not mutable gameplay state.
