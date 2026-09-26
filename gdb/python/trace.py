from __future__ import annotations

import json
import os
import subprocess
import sys
import time
import traceback
from pathlib import Path
from typing import Literal, NotRequired, TypedDict

import gdb

sys.path.insert(0, str(Path(__file__).resolve().parent))

from memory_snapshot.models import MemorySnapshot
from memory_snapshot.snapshot import SnapshotBuilder

MAX_OUTPUT_BYTES = 64 << 10  # 64 KB
TRACKER_FINALIZER = "__heap_tracker_finalize"

GCC = [
    "gcc",
    "-g",
    "-O0",
    "-fno-omit-frame-pointer",
    "-Wall",
    "-Wextra",
    "/workspace/main.c",
    "/opt/tracker/heap_tracker.o",
    "-Wl,--wrap=malloc",
    "-Wl,--wrap=calloc",
    "-Wl,--wrap=free",
    "-o",
    "/workspace/program",
]

GDB_SETTINGS = (
    "pagination off",
    "confirm off",
    "print elements 32",
    "print repeats 0",
    "max-value-size 65536",
    "debuginfod enabled off",
)


class Step(TypedDict):
    memory: MemorySnapshot | None
    output: str
    terminal: bool


class Trace(TypedDict):
    status: Literal["finished", "compile_error", "runtime_error", "limit"]
    diagnostics: str
    steps: list[Step]
    exitCode: NotRequired[int]


class Tracer:
    def __init__(self) -> None:
        self.builder = SnapshotBuilder()

        self.result: Trace = {
            "status": "runtime_error",
            "diagnostics": "A captura foi interrompida antes de concluir.",
            "steps": [],
        }

        self.signal: str | None = None  # segfault e coisas do tipo, deu ruim
        self.exited = False
        self.final_memory: MemorySnapshot | None = None

    def memory(self, final: bool = False) -> MemorySnapshot:
        body = self.builder.build(is_final=final)

        return {
            "frames": body["frames"],
            "globals": body["globals"],
            "heap": body["heap"],
            "id": f"snap-{len(self.result['steps']) + 1}",
            "createdAt": int(time.time() * 1000),
        }

    def snapshot(self, memory: MemorySnapshot | None, is_last: bool = False) -> None:
        with open("output", "rb") as output:
            raw_output = output.read(MAX_OUTPUT_BYTES + 1)

        self.result["steps"].append(
            {
                "memory": memory,
                "output": raw_output[:MAX_OUTPUT_BYTES].decode(
                    "utf-8", errors="replace"
                ),
                "terminal": is_last,
            }
        )

    def on_stop(self, event: gdb.StopEvent) -> None:
        if isinstance(event, gdb.SignalEvent):
            self.signal = event.stop_signal

    def on_exit(self, event: gdb.ExitedEvent) -> None:
        self.exited = True
        code = getattr(event, "exit_code", None)

        if code is not None:
            self.result["exitCode"] = code

    def run(self, source: str, stdin: str) -> Trace:
        Path("main.c").write_text(source, encoding="utf-8")
        Path("stdin").write_text(stdin, encoding="utf-8")

        gcc = subprocess.run(
            GCC, capture_output=True, encoding="utf-8", errors="replace"
        )
        if gcc.returncode != 0:
            return {"status": "compile_error", "diagnostics": gcc.stderr, "steps": []}

        try:
            self._run()
        except Exception:
            traceback.print_exc()  # vai pro log do server, o aluno vê a mensagem padrão

        self.result["diagnostics"] = gcc.stderr + self.result["diagnostics"]
        return self.result

    def _run(self) -> None:
        Path("output").touch()

        for setting in GDB_SETTINGS:
            gdb.execute("set " + setting)

        gdb.execute("file /workspace/program")
        gdb.execute("skip file /opt/tracker/heap_tracker.c")

        gdb.events.stop.connect(self.on_stop)
        gdb.events.exited.connect(self.on_exit)

        gdb.Breakpoint("main", temporary=True, internal=True)
        finalizer = gdb.Breakpoint(TRACKER_FINALIZER, internal=True)

        gdb.execute("run < stdin > output 2>&1", to_string=True)

        while True:
            if self.signal:
                self.result["status"] = "runtime_error"
                self.result["diagnostics"] = self.signal

                self.snapshot(self.memory(), is_last=True)
                break

            if self.exited:
                self.result["status"] = "finished"
                self.result["diagnostics"] = ""
                self.snapshot(self.final_memory, is_last=True)
                break

            frame = gdb.newest_frame()  # se ainda tiver

            if frame is not None and frame.name() == TRACKER_FINALIZER:
                self.final_memory = self.memory(final=True)
                finalizer.delete()
                gdb.execute("continue", to_string=True)
            elif is_valid_frame(frame):
                self.snapshot(self.memory())
                gdb.execute("step", to_string=True)
            else:
                gdb.execute("finish", to_string=True)


def is_valid_frame(frame: gdb.Frame | None) -> bool:
    if frame is None:
        return False

    symtab = frame.find_sal().symtab
    return symtab.fullname() == str(Path("main.c").resolve())  # avoids weird libc stuff


if __name__ == "__main__":
    request = json.load(sys.stdin)

    # o stdout do container fica só pro trace, o resto que o gdb imprime é descartado
    trace = os.fdopen(os.dup(1), "w", encoding="utf-8")
    os.dup2(os.open(os.devnull, os.O_WRONLY), 1)

    with trace:
        result = Tracer().run(request["source"], request["stdin"])
        json.dump(result, trace, separators=(",", ":"))
