run:
	go run ./cmd/server

run-debug:
	go run -tags debug ./cmd/server

build:
	go build -o bin/server ./cmd/server

tidy:
	go mod tidy

.PHONY: run run-debug build tidy
