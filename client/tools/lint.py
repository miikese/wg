#!/usr/bin/env python3
"""Pinned gdtoolkit 4.3.3; keep its parser cache inside the workspace."""
import os
from pathlib import Path
import sys

ROOT = Path(__file__).resolve().parents[2]
try:
    from gdtoolkit.parser import parser
except ImportError:
    raise SystemExit('Install gdtoolkit==4.3.3, then run python3 client/tools/lint.py.')

# gdtoolkit 4.3.3 ignores XDG_CACHE_HOME; do not change the user's HOME.
parser._cache_dirpath = str(ROOT / '.devdata/gdtoolkit-cache')
os.chdir(ROOT / 'client')
formatting = '--format' in sys.argv
if formatting:
    from gdtoolkit.formatter.__main__ import main
    sys.argv = ['gdformat', 'scripts', 'tests']
else:
    from gdtoolkit.linter.__main__ import main
    sys.argv = ['gdlint', 'scripts', 'tests']
main()
