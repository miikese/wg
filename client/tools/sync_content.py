#!/usr/bin/env python3
"""Copy authoritative JSON for native exports; --check catches stale copies."""
from pathlib import Path
import sys

ROOT = Path(__file__).resolve().parents[2]
SOURCES = ['world.json', 'items.json', 'client_hub.json', 'client_rig.json', 'social.json']
for directory in ['houses', 'missions', 'buildings']:
    SOURCES += [str(p.relative_to(ROOT / 'content')) for p in sorted((ROOT / 'content' / directory).glob('*.json'))]

if __name__ == '__main__':
    generated = ROOT / 'client/data'
    expected = set(SOURCES)
    for path in generated.rglob('*.json'):
        if str(path.relative_to(generated)) not in expected:
            if '--check' in sys.argv:
                raise SystemExit('Obsolete client content: ' + str(path))
            path.unlink()
    for relative in SOURCES:
        source = ROOT / 'content' / relative
        target = ROOT / 'client/data' / relative
        if '--check' in sys.argv:
            if not target.exists() or target.read_bytes() != source.read_bytes():
                raise SystemExit('Stale client content: ' + relative + '; run python3 client/tools/sync_content.py')
        else:
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(source.read_bytes())
    print('PASS client content matches authoritative JSON')
