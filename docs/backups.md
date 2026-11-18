# PostgreSQL backup and recovery

PostgreSQL stores accounts, characters, inventory/outfits, homes, mission history,
reward receipts, social memberships/reports and vault ledgers. Back up the whole
database, including `schema_migrations`, so receipt and balance consistency survive
restore. Redis presence/chat/rate-limit state is ephemeral; existing sessions renew
presence after restart and offline chat is not recoverable. Save gateway secrets
and operator content separately in encrypted access-controlled storage.

The [backup script](../deploy/backup.sh) makes a transactionally consistent custom
archive, checks that `pg_restore` can read its catalog, then publishes it atomically.
It leaves no published backup on failure and uses mode 0600 by default. Catalog
validation alone is not a restore drill. Use PostgreSQL 16 tools for PostgreSQL 16;
`pg_dump` must not be older than the server major. It does not require gateway downtime.

```sh
# Run as the restricted backup OS account; use a protected .pgpass/PGPASSFILE.
export PGHOST=127.0.0.1 PGPORT=5432 PGDATABASE=mission PGUSER=mission_backup
export PGPASSFILE=/etc/project-mission/backup.pgpass
sh deploy/backup.sh /var/backups/project-mission
```

Give the backup role CONNECT, schema USAGE and read access to all current/future
tables (PostgreSQL `pg_read_all_data` is convenient on a dedicated database); never
grant login outside private interfaces. Use a mode-0600 `.pgpass` line
`host:port:database:user:password`, not command-line credentials. Provision roles
and grants separately: database-only dumps do not contain cluster roles.

Schedule hourly backups with systemd/cron, alert on nonzero exit or missing files,
and copy completed archives to encrypted off-host storage. A starting policy is
24 hourly, 7 daily and 4 weekly snapshots, adjusted to measured storage and recovery
needs. Hourly snapshots have up to one hour of data loss; for a lower RPO configure
PostgreSQL WAL archiving/PITR and test it. Never delete the only verified copy.

Perform an isolated restore drill at least monthly and after migration changes:

```sh
# Connect to an isolated PostgreSQL cluster, never the live game database.
createdb mission_restore
pg_restore --exit-on-error --single-transaction --no-owner --no-privileges \
  --dbname=mission_restore /absolute/path/to/mission-backup.dump
psql --dbname=mission_restore --set=ON_ERROR_STOP=1 \
  --command='SELECT version, dirty FROM schema_migrations;'
psql --dbname=mission_restore --set=ON_ERROR_STOP=1 \
  --command='SELECT count(*), count(DISTINCT run_id) FROM mission_reward_receipts;'
```

Compare table counts, representative character balances/outfits, unique reward
receipts and vault ledger records to the source snapshot. On a **copy** of the
restored database start a gateway with the same content/version, an isolated Redis,
private HTTP address and a test JWT key; check readiness, login, inventory and a
new mission. Startup recovery intentionally fails unfinished runs, so do not start
the gateway before recording raw restore comparisons. Measure duration and record
the recovery point, archive checksum and results. The Phase 10 load harness also
performs a real backup/restore on its owned development database and compares rows.

For an incident restore, close admission and stop the gateway, preserve the damaged
database, restore to a newly named database, verify consistency/version, point
protected `DATABASE_URL` to it, start the matching release and check local readiness
before reopening Caddy. Preserve the production JWT key or deliberately invalidate
all sessions by rotating it. Use a controlled database switch rather than dropping
the production database or automatically rolling migrations backward.
