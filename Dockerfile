FROM debian:stable-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends gcc gdb libc6-dev ca-certificates \
    && rm -rf /var/lib/apt/lists/*

# tracker de heap pre-compilado com -g pro gdb avaliar
COPY tracker/heap_tracker.c /opt/tracker/heap_tracker.c
RUN gcc -g -O0 -c /opt/tracker/heap_tracker.c -o /opt/tracker/heap_tracker.o

COPY gdb/python /opt/gdb-memory-snapshot

RUN useradd -m -u 10001 runner \
    && mkdir -p /workspace \
    && chown -R runner:runner /workspace

USER runner
WORKDIR /workspace

# um container por execucao: le {"source","stdin"} do stdin e escreve o trace no stdout
ENTRYPOINT ["timeout", "-s", "KILL", "20", \
    "gdb", "--quiet", "-nx", "--batch", "-iex", "set auto-load off", \
    "-x", "/opt/gdb-memory-snapshot/trace.py"]
