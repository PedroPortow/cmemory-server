run:
	REDIS_ADDR=$${REDIS_ADDR-localhost:6379} POOL_SIZE=$${POOL_SIZE-1} go run ./cmd/server

tidy:
	go mod tidy

check:
	test -z "$$(gofmt -l .)"
	go vet ./...
	go test -race ./...
	python3 -m compileall -q gdb/python

sandbox-image:
	docker build -t tcc-sandbox:dev .

.PHONY: run tidy check sandbox-image
