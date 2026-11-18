#!/usr/bin/env python3
"""Exercise two graphical main scenes against the owned live-check gateway."""
import os
import subprocess
import tempfile
import time
from check import ROOT, godot_binary


def run_pair(env):
    with tempfile.TemporaryDirectory(prefix='phase9-pair-', dir=ROOT / '.devdata') as directory:
        processes = []
        logs = []
        files = []
        try:
            name = str(time.time_ns())[-16:]
            for role in ['A', 'B']:
                log = ROOT / '.devdata' / ('phase9-pair-' + role + '.log')
                output = log.open('w')
                files.append(output)
                logs.append(log)
                configured = env.copy()
                configured.update({'PHASE9_TEST_ROLE': role, 'PHASE9_TEST_PAIR_DIR': directory, 'PHASE9_TEST_NAME': role + name})
                processes.append(subprocess.Popen([godot_binary(), '--path', str(ROOT / 'client'), '--script', 'res://tests/session_pair.gd'],
                                                  env=configured, stdout=output, stderr=subprocess.STDOUT))
            deadline = time.monotonic() + 150
            while any(process.poll() is None for process in processes):
                for log in logs:
                    text = log.read_text()
                    if any(marker in text for marker in ['SCRIPT ERROR', 'ERROR:', 'Assertion failed', 'crashed']):
                        raise RuntimeError(text)
                if time.monotonic() > deadline:
                    raise RuntimeError('Two graphical game processes timed out.')
                time.sleep(0.2)
            for process, log in zip(processes, logs):
                text = log.read_text()
                print(text, end='', flush=True)
                if process.returncode or 'PASS graphical game process' not in text:
                    raise RuntimeError('Two-process acceptance failed.')
        finally:
            for process in processes:
                if process.poll() is None:
                    process.terminate()
                    try:
                        process.wait(timeout=5)
                    except subprocess.TimeoutExpired:
                        process.kill()
                        process.wait()
            for output in files:
                output.close()
    print('PASS two independent graphical main-scene clients', flush=True)
