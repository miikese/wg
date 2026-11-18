#!/usr/bin/env python3
"""Own local dependencies, exercise the launch build, scrape, back up and restore."""
import contextlib
import datetime
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import shutil
import signal
import socket
import subprocess
import time
import urllib.request
import uuid

ROOT = Path(__file__).resolve().parents[1]
ARTIFACTS = ROOT / '.devdata/phase10-load'
PORTS = (18090, 5432, 6379)
URL = 'http://127.0.0.1:18090'


def utc():
    return datetime.datetime.now(datetime.timezone.utc).isoformat()


def listening(port):
    try:
        with socket.create_connection(('127.0.0.1', port), timeout=0.5):
            return True
    except OSError:
        return False


def fetch(path):
    with urllib.request.urlopen(URL + path, timeout=5) as response:
        return response.read().decode()


def wait_clean():
    deadline = time.monotonic() + 5
    while json.loads(fetch('/debug/world/state'))['player_count']:
        if time.monotonic() > deadline:
            raise RuntimeError('World memberships leaked')
        time.sleep(0.1)
    return json.loads(fetch('/readyz'))


@contextlib.contextmanager
def gateway(env, name, metadata):
    occupied = [port for port in PORTS if listening(port)]
    if occupied:
        raise RuntimeError('Load run refuses occupied ports: ' + str(occupied))
    record = {'name': name, 'started_utc': utc(), 'day_length': env['WORLD_DAY_LENGTH'],
              'world_epoch': env['WORLD_EPOCH']}
    metadata['gateways'].append(record)
    with (ARTIFACTS / (name + '-gateway.log')).open('w') as log:
        process = subprocess.Popen([str(ARTIFACTS / 'gateway')], cwd=ROOT,
                                   env=env, stdout=log, stderr=subprocess.STDOUT)
        try:
            deadline = time.monotonic() + 90
            while True:
                if process.poll() is not None:
                    raise RuntimeError('Gateway exited during startup')
                try:
                    record['readiness'] = json.loads(fetch('/readyz'))
                    break
                except OSError:
                    if time.monotonic() > deadline:
                        raise RuntimeError('Gateway readiness timeout')
                    time.sleep(0.2)
            yield
            record['final_readiness'] = wait_clean()
        finally:
            if process.poll() is None:
                process.send_signal(signal.SIGTERM)
            try:
                record['exit_code'] = process.wait(timeout=30)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()
                record['exit_code'] = process.returncode
            record['closed_ports'] = {str(port): not listening(port) for port in PORTS}
            record['finished_utc'] = utc()
            if record['exit_code'] != 0 or not all(record['closed_ports'].values()):
                raise RuntimeError('Owned gateway/dependency shutdown failed')


def workload(env, name, metadata, **settings):
    botenv = env.copy()
    for key in ('BOT_PREFIX', 'BOT_PASSWORD', 'BOT_MISSION', 'BOT_GROUP', 'BOT_PARTNER'):
        botenv.pop(key, None)
    botenv.update(BOT_URL=URL, BOT_ZONE='hub', BOT_COMPRESSION='true')
    botenv.update(settings)
    record = {'name': name, 'started_utc': utc(), 'settings': settings}
    metadata['workloads'].append(record)
    report_path = ARTIFACTS / (name + '-report.json')
    with report_path.open('w') as output, (ARTIFACTS / (name + '-bot.log')).open('w') as log:
        process = subprocess.Popen([str(ARTIFACTS / 'bot')], cwd=ROOT, env=botenv,
                                   stdout=output, stderr=log)
        try:
            deadline = time.monotonic() + 300
            sample = 0
            while process.poll() is None:
                metrics = fetch('/metrics')
                if 'mission_world_ticks_total' not in metrics:
                    raise RuntimeError('Prometheus telemetry absent')
                (ARTIFACTS / f'{name}-metrics-{sample:03d}.txt').write_text(metrics)
                sample += 1
                if time.monotonic() > deadline:
                    raise RuntimeError(name + ' workload timed out')
                time.sleep(5)
            record['exit_code'] = process.returncode
            record['metrics_samples'] = sample
            if process.returncode:
                raise RuntimeError(name + ' bot failed; inspect ' + str(log.name))
        finally:
            if process.poll() is None:
                process.send_signal(signal.SIGTERM)
                try:
                    process.wait(timeout=15)
                except subprocess.TimeoutExpired:
                    process.kill()
                    process.wait()
    report = json.loads(report_path.read_text())
    record['report'] = report
    record['finished_utc'] = utc()
    record['final_readiness'] = wait_clean()
    final_metrics = fetch('/metrics')
    if not re.search(r'^mission_websocket_connections 0$', final_metrics, re.MULTILINE):
        raise RuntimeError('Upgraded sockets leaked')
    (ARTIFACTS / (name + '-metrics-final.txt')).write_text(final_metrics)
    print('PASS ' + name + ': ' + str(report.get('duration_seconds')) + ' seconds', flush=True)
    return report


def psql(env, sql, database='mission'):
    runenv = env.copy()
    runenv['PGDATABASE'] = database
    result = subprocess.run(['psql', '-X', '-A', '-t', '-v', 'ON_ERROR_STOP=1'],
                            input=sql, text=True, capture_output=True, env=runenv,
                            cwd=ROOT, check=True, timeout=30)
    return result.stdout.strip()


def reward_proof(env, report, humans, xp, coins):
    column = 'team_id' if 'team_id' in report else 'id'
    identifier = str(uuid.UUID(report.get('team_id', report.get('run_id'))))
    proof = json.loads(psql(env, f"""
SELECT json_build_object('runs', count(*), 'success', count(*) FILTER (WHERE r.state='success'),
 'receipts', count(q.run_id), 'min_xp', min(c.xp), 'max_xp', max(c.xp),
 'min_coins', min(c.coins), 'max_coins', max(c.coins),
 'drops', count(*) FILTER (WHERE EXISTS
  (SELECT 1 FROM inventory i WHERE i.player_id=r.player_id AND i.item_id='solar_halo')))
FROM mission_runs r JOIN characters c ON c.id=r.character_id
LEFT JOIN mission_reward_receipts q ON q.run_id=r.id WHERE r.{column}='{identifier}';
"""))
    expected = {'runs': humans, 'success': humans, 'receipts': humans, 'drops': humans,
                'min_xp': xp, 'max_xp': xp, 'min_coins': coins, 'max_coins': coins}
    if proof != expected:
        raise RuntimeError('Independent durable reward check failed: ' + str(proof))
    return proof


def fingerprints(env, database):
    tables = psql(env, "SELECT tablename FROM pg_tables WHERE schemaname='public' ORDER BY tablename;", database).splitlines()
    result = {}
    for table in tables:
        if not re.fullmatch(r'[a-z_]+', table):
            raise RuntimeError('Unexpected table name')
        result[table] = psql(env, f"SELECT count(*), md5(string_agg(row_to_json(t)::text, E'\\n' ORDER BY row_to_json(t)::text)) FROM public.{table} t;", database)
    return result


def backup_restore(env):
    before = fingerprints(env, 'mission')
    result = subprocess.run(['sh', str(ROOT / 'deploy/backup.sh'), str(ARTIFACTS / 'backups')],
                            env=env, capture_output=True, text=True, check=True, timeout=60)
    archive = Path(result.stdout.strip())
    if archive.stat().st_mode & 0o077:
        raise RuntimeError('Backup permissions are not private')
    restored = 'phase10_restore_' + uuid.uuid4().hex
    psql(env, 'CREATE DATABASE ' + restored + ';')
    try:
        subprocess.run(['pg_restore', '--exit-on-error', '--single-transaction', '--no-owner',
                        '--no-privileges', '--dbname=' + restored, str(archive)],
                       env=env, check=True, timeout=60, capture_output=True)
        after = fingerprints(env, restored)
        if before != after:
            raise RuntimeError('Restored database row counts/fingerprints differ')
        return {'tables_verified': len(before), 'rows_and_fingerprints': before,
                'archive_sha256': hashlib.sha256(archive.read_bytes()).hexdigest(),
                'archive_bytes': archive.stat().st_size}
    finally:
        psql(env, 'DROP DATABASE ' + restored + ';')


def main():
    ARTIFACTS.mkdir(parents=True, exist_ok=True)
    env = os.environ.copy()
    env.update(GOCACHE=str(ROOT / '.gocache'), GOMODCACHE=str(ROOT / '.gomodcache'),
               GOPATH=str(ROOT / '.gopath'), GOMAXPROCS='2', PGHOST='127.0.0.1',
               PGPORT='5432', PGUSER='mission', PGPASSWORD='mission', PGDATABASE='mission')
    if env.get('PG_BIN'):
        env['PATH'] = env['PG_BIN'] + os.pathsep + env.get('PATH', '')
    for binary in ('psql', 'pg_dump', 'pg_restore'):
        if not shutil.which(binary, path=env['PATH']):
            raise RuntimeError('PostgreSQL 16+ tools required: set PG_BIN or PATH')
    metadata = {'started_utc': utc(), 'source_commit': env.get('PHASE10_SOURCE_COMMIT', 'working tree'),
                'host': platform.platform(), 'logical_cpus': os.cpu_count(), 'gomaxprocs': 2,
                'compression': True, 'api_rate_limit': 10000, 'auth_rate_limit': 10000,
                'gateways': [], 'workloads': [], 'passed': False}
    try:
        for binary in ('gateway', 'bot'):
            subprocess.run(['go', 'build', '-p', '1', '-trimpath', '-o', str(ARTIFACTS / binary),
                            './server/cmd/' + binary], cwd=ROOT, env=env, check=True)
        env.update(APP_ENV='development', DEV_EMBEDDED_DEPS='true', HTTP_ADDR='127.0.0.1:18090',
                   DATABASE_URL='postgres://mission:mission@127.0.0.1:5432/mission?sslmode=disable',
                   REDIS_ADDR='127.0.0.1:6379', REDIS_PASSWORD='', JWT_SECRET='',
                   TRUSTED_PROXY_CIDRS='', API_RATE_LIMIT='10000', AUTH_RATE_LIMIT='10000',
                   WS_MAX_CONNECTIONS='1024', WS_MAX_PER_PLAYER='2',
                   WORLD_DAY_LENGTH='20s', WORLD_EPOCH='2026-01-01T00:00:00Z')
        with gateway(env, 'roaming', metadata):
            report = workload(env, 'roaming-100', metadata, BOT_COUNT='100', BOT_DURATION='60s')
            if (report['disconnected_bots'] or report['acknowledged_bots'] != 100 or
                    report['max_clock_skew_ms'] > 2 or
                    not all(report['events'].get(event, 0) for event in ('dawn', 'day', 'dusk', 'night'))):
                raise RuntimeError('Roaming acceptance failed')
        epoch = datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(minutes=21)
        env.update(WORLD_DAY_LENGTH='24m', WORLD_EPOCH=epoch.strftime('%Y-%m-%dT%H:%M:%SZ'))
        with gateway(env, 'missions', metadata):
            for name, settings, humans, xp, coins in (
                ('solo', {'BOT_MISSION': 'first_delivery'}, 1, 100, 25),
                ('partner', {'BOT_MISSION': 'night_delivery', 'BOT_PARTNER': 'queue'}, 2, 250, 70),
                ('partner-invite', {'BOT_MISSION': 'night_delivery', 'BOT_PARTNER': 'invite'}, 2, 250, 70),
                ('npc', {'BOT_MISSION': 'night_delivery', 'BOT_PARTNER': 'npc'}, 1, 250, 70),
                ('group-20', {'BOT_MISSION': 'operation_blackout', 'BOT_GROUP': 'true'}, 20, 700, 350),
            ):
                report = workload(env, name, metadata, BOT_COUNT=str(humans), BOT_DURATION='120s', **settings)
                metadata['workloads'][-1]['durable_rewards'] = reward_proof(env, report, humans, xp, coins)
            metadata['backup_restore'] = backup_restore(env)
            print('PASS backup/restore: all public table rows match', flush=True)
        metadata['passed'] = True
    except Exception as error:
        metadata['error'] = str(error)
        raise
    finally:
        metadata['finished_utc'] = utc()
        (ARTIFACTS / 'metadata.json').write_text(json.dumps(metadata, indent=2) + '\n')


if __name__ == '__main__':
    main()
