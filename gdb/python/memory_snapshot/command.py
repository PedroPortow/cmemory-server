import json
import traceback

import gdb

from . import snapshot

# gc não leve minha instancia
_command = None


class SnapshotCommand(gdb.MICommand):
    def __init__(self):
        super().__init__(
            "-memory-snapshot"
        )  # REGISTRA NO GDB/MI O COMANDO -MEMORY-SNAPSHOT

    def invoke(self, argv):
        if len(argv) > 1 or (argv and argv[0] != "--final"):
            raise gdb.GdbError("memory-snapshot: argumento inesperado %r" % argv)
        is_final = bool(argv)

        try:
            payload = snapshot.build(is_final)
        except Exception as err:
            # O traceback vai junto!!
            raise gdb.GdbError(
                "memory-snapshot falhou: %s\n%s" % (err, traceback.format_exc())
            )

        return {"json": json.dumps(payload, separators=(",", ":"))}


def register():
    global _command
    _command = SnapshotCommand()  # cria e mantém viva a instância global do comando MI
