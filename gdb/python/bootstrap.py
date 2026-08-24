# `source /opt/gdb-memory-snapshot/bootstrap.py`.
import os
import sys

_ROOT = os.path.dirname(os.path.abspath(__file__))
if _ROOT not in sys.path:
    sys.path.insert(0, _ROOT)

from memory_snapshot.command import register

register()
