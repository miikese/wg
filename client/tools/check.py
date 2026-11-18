#!/usr/bin/env python3
"""Run Godot with writable local caches and fail on script/runtime errors."""
import os
from pathlib import Path
import shutil
import subprocess
import sys
import queue
import threading
import time

ROOT = Path(__file__).resolve().parents[2]
CLIENT = ROOT / 'client'

def godot_env():
    env = os.environ.copy()
    for variable, directory in [('XDG_DATA_HOME', 'user'), ('XDG_CONFIG_HOME', 'config'), ('XDG_CACHE_HOME', 'cache')]:
        path = ROOT / '.devdata/godot' / directory
        path.mkdir(parents=True, exist_ok=True)
        env[variable] = str(path)
    return env

def godot_binary():
    binary = os.environ.get('GODOT') or shutil.which('godot4') or shutil.which('godot')
    local = ROOT / '.devdata/godot/Godot_v4.3-stable_linux.x86_64'
    if not binary and local.exists():
        binary = str(local)
    if not binary:
        raise SystemExit('Godot 4.3+ required; set GODOT=/path/to/godot.')
    return binary

def run(*arguments, timeout=90, env=None, headless=True):
    mode = ['--headless'] if headless else []
    process = subprocess.Popen([godot_binary(), *mode, '--path', str(CLIENT), *arguments],
                               env=env or godot_env(), text=True, stdout=subprocess.PIPE,
                               stderr=subprocess.STDOUT)
    output = queue.Queue()
    def read_output():
        for line in process.stdout:
            output.put(line)
        output.put(None)
    reader = threading.Thread(target=read_output, daemon=True)
    reader.start()
    lines = []
    deadline = time.monotonic() + timeout
    try:
        while True:
            if time.monotonic() > deadline:
                raise RuntimeError('Godot check timed out: ' + ' '.join(arguments))
            try:
                line = output.get(timeout=0.25)
            except queue.Empty:
                continue
            if line is None:
                break
            print(line, end='', flush=True)
            lines.append(line)
            if any(marker in line for marker in ['SCRIPT ERROR', 'ERROR:', 'Assertion failed', 'crashed']):
                raise RuntimeError('Godot check failed: ' + line.strip())
        if process.wait(timeout=5):
            raise RuntimeError('Godot exited with ' + str(process.returncode))
        return ''.join(lines)
    finally:
        if process.poll() is None:
            process.terminate()
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()
        reader.join(timeout=2)
        process.stdout.close()

if __name__ == '__main__':
    subprocess.run([sys.executable, str(CLIENT / 'tools/sync_content.py'), '--check'], check=True)
    run('--editor', '--quit')
    for test in sorted((CLIENT / 'tests').glob('*_test.gd')):
        output = run('--script', 'res://tests/' + test.name)
        if 'PASS ' not in output:
            raise SystemExit('Missing PASS marker for ' + test.name)
    run('--quit-after', '5')
    if os.environ.get('DISPLAY'):
        for test in sorted((CLIENT / 'tests').glob('*_render.gd')):
            output = run('--script', 'res://tests/' + test.name, headless=False)
            if 'PASS ' not in output:
                raise SystemExit('Missing rendering PASS marker')
    else:
        print('No display: graphical checks require the manual notes.')
