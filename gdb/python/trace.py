from __future__ import annotations

import json
import os
import sys
import time
from pathlib import Path
from typing import Literal, NotRequired, TypedDict

import gdb

sys.path.insert(0, str(Path(__file__).resolve().parent))

from memory_snapshot.models import MemorySnapshot
from memory_snapshot.snapshot import SnapshotBuilder

MAX_OUTPUT_BYTES = 64 << 10  # 64 KB
MAX_TRACE_BYTES = 16 << 20  # 16 KB
TRACKER_FINALIZER = "__heap_tracker_finalize"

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
    is_last: bool


class Trace(TypedDict):
    status: Literal["finished", "runtime_error", "limit"]
    diagnostics: str
    steps: list[Step]
    exitCode: NotRequired[int]


class Tracer:
    def __init__(self) -> None:
        self.builder = SnapshotBuilder()

        self.trace: Trace = {
            "status": "runtime_error",
            "diagnostics": "A captura foi interrompida antes de concluir.",
            "steps": [],
        }

        self.signal: str | None = None  # segfault e coisas do tipo, deu ruim
        self.exited = False
        self.final_memory: MemorySnapshot | None = None

    def save(self) -> None:
        data = json.dumps(self.trace, ensure_ascii=True, separators=(",", ":")).encode()
        Path("trace.tmp").write_bytes(data)
        os.replace("trace.tmp", "trace.json")

    def memory(self, final: bool = False) -> MemorySnapshot:
        body = self.builder.build(is_final=final)

        return {
            "frames": body["frames"],
            "globals": body["globals"],
            "heap": body["heap"],
            "id": f"snap-{len(self.trace['steps']) + 1}",
            "createdAt": int(time.time() * 1000),
        }

    def snapshot(self, memory: MemorySnapshot | None, is_last: bool = False) -> None:
        with open("output", "rb") as output:
            raw_output = output.read(MAX_OUTPUT_BYTES + 1)

        self.trace["steps"].append(
            {
                "memory": memory,
                "output": raw_output[:MAX_OUTPUT_BYTES].decode(
                    "utf-8", errors="replace"
                ),
                "is_last": is_last,
            }
        )
        self.save()

    def on_stop(self, event: gdb.StopEvent) -> None:
        if isinstance(event, gdb.SignalEvent):
            self.signal = event.stop_signal

    def on_exit(self, event: gdb.ExitedEvent) -> None:
        self.exited = True
        code = getattr(event, "exit_code", None)

        if code is not None:
            self.trace["exitCode"] = code

    def run(self) -> None:
        self.save()
        Path("output").touch()

        try:
            for setting in GDB_SETTINGS:
                gdb.execute("set " + setting)

            gdb.execute("skip file /opt/tracker/heap_tracker.c")

            gdb.events.stop.connect(self.on_stop)
            gdb.events.exited.connect(self.on_exit)

            gdb.Breakpoint("main", temporary=True, internal=True)
            finalizer = gdb.Breakpoint(TRACKER_FINALIZER, internal=True)

            gdb.execute("run < stdin > output 2>&1", to_string=True)

            while True:
                if self.signal:
                    self.trace["status"] = "runtime_error"
                    self.trace["diagnostics"] = self.signal

                    self.snapshot(self.memory(), is_last=True)
                    break

                if self.exited:
                    self.trace["status"] = "finished"
                    self.trace["diagnostics"] = ""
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
        finally:
            self.save()


def is_valid_frame(frame: gdb.Frame | None) -> bool:
    if frame is None:
        return False

    symtab = frame.find_sal().symtab
    return symtab.fullname() == str(Path("main.c").resolve())  # avoids weird libc stuff


Tracer().run()
