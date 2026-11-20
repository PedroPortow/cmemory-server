
import json
import os
import subprocess
import sys
import traceback
from pathlib import Path
from typing import Any

import gdb

sys.path.insert(0, os.path.dirname(__file__))  # o gdb -x não põe a pasta do script no path

import snapshot

COMPILE_CMD = (
    "gcc",
    "-g",
    "-Wall",
    "-Wextra",
    "/workspace/main.c",
    "/opt/tracker/heap_tracker.o",
    "-Wl,--wrap=malloc",
    "-Wl,--wrap=calloc",
    "-Wl,--wrap=free",
    "-Wl,-z,now",  # resolve a libc no load, senão o primeiro step em cada função atravessa o resolver
    "-o",
    "/workspace/program",
)

GDB_SETTINGS = (
    "pagination off",
    "confirm off",
    "print elements 32",
    "print repeats 0",
    "max-value-size unlimited",
    "debuginfod enabled off",
)

DEADLINE_SECONDS = 10
MAX_TRACE_BYTES = 30 << 20  # 32 MB. Precisa de validação
MAX_OUTPUT_BYTES = 64 << 10

SIGNAL_MESSAGES = {
    "SIGSEGV": "Segmentation fault: acesso a endereço de memória inválido.",
    "SIGFPE": "Erro aritmético: divisão por zero ou operação inválida.",
    "SIGABRT": "Programa abortado: free duplo, heap corrompida ou assert que falhou.",
    "SIGBUS": "Bus error: acesso a memória desalinhado ou inexistente.",
}

last_stop: gdb.StopEvent | None = None
last_heap: str | None = None
steps: list[dict[str, Any]] = []
trace_bytes = 0


def on_stop(event: gdb.StopEvent) -> None:
    global last_stop
    last_stop = event

def compile(source: str) -> subprocess.CompletedProcess[str]:
    Path("main.c").write_text(source, encoding="utf-8")
    return subprocess.run(COMPILE_CMD, capture_output=True, encoding="utf-8", errors="replace")

def start() -> None:
    Path("output").touch()

    for setting in GDB_SETTINGS:
        gdb.execute("set " + setting)

    gdb.execute("file /workspace/program")
    gdb.execute("skip file /opt/tracker/heap_tracker.c")  # o step não entra no __wrap_malloc

    gdb.events.stop.connect(on_stop)
    gdb.Breakpoint("main", temporary=True, internal=True)
    gdb.execute("run < /dev/null > output 2>&1", to_string=True)  # sem stdin: scanf recebe EOF na hora


def step_until_end() -> dict[str, Any]:
    subprocess.Popen(["sh", "-c", f"sleep {DEADLINE_SECONDS} && kill -INT {gdb.selected_inferior().pid}"])

    while gdb.selected_inferior().pid and not isinstance(last_stop, gdb.SignalEvent):
        memory = snapshot.build()

        if trace_bytes >= MAX_TRACE_BYTES:
            add_step(memory, is_last=True)
            return {"status": "limit", "diagnostics": "Limite de memória capturada atingido."}

        add_step(memory, is_last=False)
        gdb.execute("step", to_string=True)

    if isinstance(last_stop, gdb.SignalEvent):
        add_step(snapshot.build(), is_last=True)

        if last_stop.stop_signal == "SIGINT":
            return {"status": "limit", "diagnostics": f"Limite de {DEADLINE_SECONDS}s atingido.", "cacheable": False}
        return {"status": "runtime_error", "diagnostics": describe_signal(last_stop.stop_signal)}

    # o processo já terminou? repete a última memória com a saída completa
    add_step(memory, is_last=True)

    result: dict[str, Any] = {"status": "finished", "diagnostics": ""}
    if (code := gdb.convenience_variable("_exitcode")) is not None:  # vazio se morreu por SIGKILL
        result["exitCode"] = int(code)

    return result


def describe_signal(signal: str) -> str:
    message = SIGNAL_MESSAGES.get(signal, "Programa encerrado por um sinal")

    # o crash pode estourar dentro de uma funcao da libc por exemplo (strlen(NULL))
    frame = gdb.newest_frame()
    while frame and not (frame.find_sal().symtab and frame.find_sal().symtab.filename.endswith("main.c")):
        frame = frame.older()

    where = f" na linha {frame.find_sal().line}" if frame else ""
    return f"{message} ({signal}){where}."


def add_step(memory: dict[str, Any], is_last: bool) -> None:
    global last_heap, trace_bytes

    heap = json.dumps(memory["heap"], separators=(",", ":"))
    if heap == last_heap:
        memory = {key: value for key, value in memory.items() if key != "heap"}

    last_heap = heap

    with open("output", "rb") as file:
        output = file.read(MAX_OUTPUT_BYTES).decode("utf-8", errors="replace")

    step = {"memory": memory, "output": output, "isLast": is_last}
    steps.append(step)
    trace_bytes += len(json.dumps(step, separators=(",", ":")))


def run(source: str) -> dict[str, Any]:
    gcc = compile(source)

    if gcc.returncode != 0:
        return {"status": "compile_error", "diagnostics": gcc.stderr}

    start()
    result = step_until_end()
    result["diagnostics"] = gcc.stderr + result["diagnostics"]  # warnings do -Wall/-Wextra
    return result


if __name__ == "__main__":
    request = json.load(sys.stdin)

    # o stdout do container fica só pro trace, o resto que o gdb imprime é descartado
    out = os.fdopen(os.dup(1), "w", encoding="utf-8")
    os.dup2(os.open(os.devnull, os.O_WRONLY), 1)

    try:
        result = run(request["source"])
    except Exception:
        traceback.print_exc()  # log do server so
        result = {"status": "runtime_error", "diagnostics": "A captura foi interrompida antes de concluir.", "cacheable": False}

    result.setdefault("cacheable", True)  # por último: o Cacheable do cache.go olha o fim do JSON

    out.write(json.dumps({"steps": steps, **result}, separators=(",", ":")))  # dumps usa o encoder em C, o dump não
    out.close()
