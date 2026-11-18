#!/usr/bin/env python3
"""Own a development gateway, run native Godot acceptance, then stop it."""
import os
import signal
import subprocess
import time
import urllib.request
from check import ROOT, godot_env, run

if __name__ == '__main__':
    env = godot_env()
    env.update({'GOCACHE': str(ROOT / '.gocache'), 'GOMODCACHE': str(ROOT / '.gomodcache'), 'GOPATH': str(ROOT / '.gopath')})
    binary = ROOT / '.devdata/phase9-gateway'
    subprocess.run(['go', 'build', '-o', str(binary), './server/cmd/gateway'], cwd=ROOT, env=env, check=True)
    env.update({'APP_ENV': 'development', 'DEV_EMBEDDED_DEPS': 'true', 'HTTP_ADDR': '127.0.0.1:18089', 'AUTH_RATE_LIMIT': '1000', 'WORLD_DAY_LENGTH': '20s', 'PROJECT_MISSION_URL': 'http://127.0.0.1:18089'})
    log = ROOT / '.devdata/phase9-live-gateway.log'
    with log.open('w') as output:
        gateway = subprocess.Popen([str(binary)], cwd=ROOT, env=env, stdout=output, stderr=subprocess.STDOUT, start_new_session=True)
        try:
            deadline = time.monotonic() + 90
            while True:
                if gateway.poll() is not None:
                    raise RuntimeError(log.read_text())
                try:
                    with urllib.request.urlopen(env['PROJECT_MISSION_URL'] + '/readyz', timeout=2) as response:
                        if response.status == 200:
                            break
                except OSError:
                    pass
                if time.monotonic() > deadline:
                    raise RuntimeError('Gateway readiness timed out: ' + log.read_text())
                time.sleep(0.2)
            for test in sorted((ROOT / 'client/tests').glob('*_live.gd')):
                result = run('--script', 'res://tests/' + test.name, timeout=150, env=env)
                if 'PASS ' not in result:
                    raise RuntimeError('Missing live PASS marker')
            if os.environ.get('DISPLAY'):
                from pair_check import run_pair
                print('Starting two graphical main-scene clients…', flush=True)
                run_pair(env)
            else:
                print('No display: two-window acceptance uses docs/phase9-client-test.md.', flush=True)
        finally:
            if gateway.poll() is None:
                os.killpg(gateway.pid, signal.SIGTERM)
                try:
                    gateway.wait(timeout=20)
                except subprocess.TimeoutExpired:
                    os.killpg(gateway.pid, signal.SIGKILL)
                    gateway.wait()
            if gateway.returncode:
                raise RuntimeError('Gateway exited with ' + str(gateway.returncode))
    print('PASS live checks and graceful gateway shutdown')
