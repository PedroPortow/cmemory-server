from __future__ import annotations

import json
import traceback
from collections.abc import Sequence

import gdb

from .snapshot import SnapshotBuilder

_command: SnapshotCommand | None = None


class SnapshotCommand(gdb.MICommand):
    def __init__(self) -> None:
        super().__init__("-memory-snapshot")
        self._snapshot_builder = SnapshotBuilder()

    def invoke(self, arguments: Sequence[str]) -> dict[str, object]:
        if len(arguments) > 1 or (arguments and arguments[0] != "--final"):
            raise gdb.GdbError(f"memory-snapshot: argumento inesperado {arguments!r}")
        is_final = bool(arguments)

        try:
            payload = self._snapshot_builder.build(is_final)
        except Exception as err:
            # Inclui o traceback para o worker registrar a causa original.
            raise gdb.GdbError(
                f"memory-snapshot falhou: {err}\n{traceback.format_exc()}"
            )

        return {"json": json.dumps(payload, separators=(",", ":"))}


def register() -> None:
    global _command
    _command = SnapshotCommand()
