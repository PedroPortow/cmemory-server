run:
	SANDBOX_IMAGE=tcc-sandbox:dev go run ./cmd/server

run-debug:
	SANDBOX_IMAGE=tcc-sandbox:dev go run -tags debug ./cmd/server

build:
	go build -o bin/server ./cmd/server

tidy:
	go mod tidy

sandbox-image:
	docker build -t tcc-sandbox:dev .

.PHONY: run run-debug build tidy sandbox-image
