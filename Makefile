run:
	SANDBOX_IMAGE=tcc-sandbox:dev go run ./cmd/server

run-debug:
	SANDBOX_IMAGE=tcc-sandbox:dev go run -tags debug ./cmd/server

build:
	go build -o bin/server ./cmd/server

tidy:
	go mod tidy

check:
	test -z "$$(gofmt -l .)"
	go vet ./...
	go test -race ./...
	cd gdb/python && python3 -m unittest discover -s tests

sandbox-image:
	docker build -t tcc-sandbox:dev .

.PHONY: run run-debug build tidy check sandbox-image
