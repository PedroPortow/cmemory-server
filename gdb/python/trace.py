
import json
import os
import subprocess
import sys
import traceback
from pathlib import Path
from typing import Any, TextIO

import gdb

sys.path.insert(0, os.path.dirname(__file__))  # o gdb -x não põe a pasta do script no path

import snapshot

COMPILE_CMD = (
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
    "-Wl,-z,now",  # resolve a libc no load, senão o primeiro step em cada função atravessa o resolver
    "-o",
    "/workspace/program",
)

GDB_SETTINGS = (
    "pagination off",
    "confirm off",
    "print elements 32",
    "print repeats 0",
    "max-value-size 65536",
    "debuginfod enabled off",
)

DEADLINE_SECONDS = 15  # antes do timeout -s KILL 20 do Dockerfile, que corta o JSON no meio
MAX_TRACE_BYTES = 30 << 20  # abaixo do MaxTraceBytes (32 MB) do runner.go
MAX_OUTPUT_BYTES = 64 << 10  # cada passo carrega o output inteiro

SIGNAL_MESSAGES = {
    "SIGSEGV": "Segmentation fault: acesso a endereço de memória inválido.",
    "SIGFPE": "Erro aritmético: divisão por zero ou operação inválida.",
    "SIGABRT": "Programa abortado: free duplo, heap corrompida ou assert que falhou.",
    "SIGBUS": "Bus error: acesso a memória desalinhado ou inexistente.",
}

last_stop: gdb.StopEvent | None = None
last_heap: str | None = None
step_count = 0
trace_bytes = 0


def on_stop(event: gdb.StopEvent) -> None:
    global last_stop
    last_stop = event

def compile(source: str) -> subprocess.CompletedProcess[str]:
    Path("main.c").write_text(source, encoding="utf-8")
    return subprocess.run(COMPILE_CMD, capture_output=True, encoding="utf-8", errors="replace")

def start(stdin: str) -> None:
    Path("stdin").write_text(stdin, encoding="utf-8")
    Path("output").touch()

    for setting in GDB_SETTINGS:
        gdb.execute("set " + setting)

    gdb.execute("file /workspace/program")
    gdb.execute("skip file /opt/tracker/heap_tracker.c")  # o step não entra no __wrap_malloc

    gdb.events.stop.connect(on_stop)
    gdb.Breakpoint("main", temporary=True, internal=True)
    gdb.execute("run < stdin > output 2>&1", to_string=True)


def step_until_end(out: TextIO) -> dict[str, Any]:
    # um while (TRUE) da vida numa linha só trava dentro do step, então quem corta o tempo é um processo de fora.
    # o SIGINT faz o gdb parar o programa e o step volta
    subprocess.Popen(["sh", "-c", f"sleep {DEADLINE_SECONDS} && kill -INT {gdb.selected_inferior().pid}"])

    while gdb.selected_inferior().pid and not isinstance(last_stop, gdb.SignalEvent):
        memory = snapshot.build()

        if trace_bytes >= MAX_TRACE_BYTES:
            write_step(out, memory, is_last=True)
            return {"status": "limit", "diagnostics": "Limite de memória capturada atingido."}

        write_step(out, memory, is_last=False)
        gdb.execute("step", to_string=True)

    if isinstance(last_stop, gdb.SignalEvent):
        write_step(out, snapshot.build(), is_last=True)

        if last_stop.stop_signal == "SIGINT":
            return {"status": "limit", "diagnostics": f"Limite de {DEADLINE_SECONDS}s atingido.", "cacheable": False}
        return {"status": "runtime_error", "diagnostics": describe_signal(last_stop.stop_signal)}

    # o processo já terminou? repete a última memória com a saída completa
    write_step(out, memory, is_last=True)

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


def write_step(out: TextIO, memory: dict[str, Any], is_last: bool) -> None:
    global last_heap, step_count, trace_bytes

    heap = json.dumps(memory["heap"], separators=(",", ":"))
    if heap == last_heap:
        memory = {key: value for key, value in memory.items() if key != "heap"}

    last_heap = heap

    with open("output", "rb") as file:
        output = file.read(MAX_OUTPUT_BYTES).decode("utf-8", errors="replace")

    step = json.dumps({"memory": memory, "output": output, "isLast": is_last}, separators=(",", ":"))
    out.write(("," if step_count else "") + step)
    step_count += 1
    trace_bytes += len(step)


def run(source: str, stdin: str, out: TextIO) -> dict[str, Any]:
    gcc = compile(source)

    if gcc.returncode != 0:
        return {"status": "compile_error", "diagnostics": gcc.stderr}

    start(stdin)
    result = step_until_end(out)
    result["diagnostics"] = gcc.stderr + result["diagnostics"]  # warnings do -Wall/-Wextra
    return result


if __name__ == "__main__":
    request = json.load(sys.stdin)

    # o stdout do container fica só pro trace, o resto que o gdb imprime é descartado
    out = os.fdopen(os.dup(1), "w", encoding="utf-8")
    os.dup2(os.open(os.devnull, os.O_WRONLY), 1)

    out.write('{"steps":[')
    try:
        result = run(request["source"], request["stdin"], out)
    except Exception:
        traceback.print_exc()  # log do server so
        result = {"status": "runtime_error", "diagnostics": "A captura foi interrompida antes de concluir.", "cacheable": False}

    result.setdefault("cacheable", True)

    out.write("]," + json.dumps(result, separators=(",", ":"))[1:])
    out.close()
