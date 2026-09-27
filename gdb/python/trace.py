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

MAX_STEPS = 2000000000
MAX_OUTPUT_BYTES = 64 << 10  # 64 KB

MAX_TRACE_BYTES = 30 << 20  # abaixo do MaxTraceBytes do runner.go
DEADLINE_SECONDS = 50  # 15 segs??, antes do timeout do contianer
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
    isLast: bool


class Trace(TypedDict):
    status: Literal["finished", "compile_error", "runtime_error", "limit"]
    diagnostics: str
    steps: list[str]  # cada passo já serializado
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
        self.trace_bytes = 0
        self.last_heap: str | None = None
        self.deadline = time.monotonic() + DEADLINE_SECONDS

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

        # a heap só vai quando muda, isso economiza um pouco no tamanho do snapshot
        # TODO: o ideal seria a cada step mandar somente o delta das mudanças q tiveram. Pra isso todo variable e tal precisrai ter um ID
        # possivelmente.... mas eu acho que o gargalo vai continuar sendo o tempo de execucao, n adiantam otimizar mais o tamanho do snapshot
        # por enquanto
        if memory is not None:
            heap = json.dumps(memory["heap"], separators=(",", ":"))

            if heap == self.last_heap:
                del memory["heap"]
            self.last_heap = heap

        step: Step = {
            "memory": memory,
            "output": raw_output[:MAX_OUTPUT_BYTES].decode("utf-8", errors="replace"),
            "isLast": is_last,
        }

        # serializa na hora pra não acumular snapshot gigante em memória
        encoded_step = json.dumps(step, separators=(",", ":"))
        self.trace_bytes += len(encoded_step)
        self.result["steps"].append(encoded_step)

    def limit(self) -> str | None:
        if len(self.result["steps"]) >= MAX_STEPS - 1:
            return f"Limite de {MAX_STEPS} passos atingido."
        if self.trace_bytes >= MAX_TRACE_BYTES:
            return "Limite de memória capturada atingido."
        if time.monotonic() >= self.deadline:
            return f"Limite de {DEADLINE_SECONDS} segundos atingido."
        return None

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
                if reason := self.limit():
                    self.result["status"] = "limit"
                    self.result["diagnostics"] = reason
                    self.snapshot(self.memory(), is_last=True)
                    break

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
        steps = ",".join(result.pop("steps"))
        header = json.dumps(result, separators=(",", ":"))
        trace.write(f'{header[:-1]},"steps":[{steps}]}}')
