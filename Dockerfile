FROM golang:1.25-bookworm AS runner-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/gdb-worker ./cmd/gdb-worker

FROM debian:stable-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends gcc gdb libc6-dev ca-certificates \
    && rm -rf /var/lib/apt/lists/*

COPY --from=runner-build /out/gdb-worker /usr/local/bin/gdb-worker

# tracker de heap pre-compilado com -g pro gdb avaliar
COPY tracker/heap_tracker.c /opt/tracker/heap_tracker.c
RUN gcc -g -O0 -c /opt/tracker/heap_tracker.c -o /opt/tracker/heap_tracker.o

# modulo Python que monta o snapshot dentro do GDB
COPY gdb/python /opt/gdb-memory-snapshot

RUN useradd -m -u 10001 runner \
    && mkdir -p /workspace \
    && chown -R runner:runner /workspace

USER runner
WORKDIR /workspace

CMD ["sleep", "infinity"]
