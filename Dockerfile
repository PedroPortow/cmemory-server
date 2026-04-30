FROM golang:1.25-bookworm AS runner-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/gdb-runner ./cmd/gdb-runner

FROM debian:stable-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends gcc gdb libc6-dev ca-certificates \
    && rm -rf /var/lib/apt/lists/*

COPY --from=runner-build /out/gdb-runner /usr/local/bin/gdb-runner

RUN useradd -m -u 10001 runner \
    && mkdir -p /workspace \
    && chown -R runner:runner /workspace

USER runner
WORKDIR /workspace

CMD ["sleep", "infinity"]
