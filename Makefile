run:
	REDIS_ADDR=$${REDIS_ADDR-localhost:6379} go run ./cmd/server

build:
	go build -o bin/server ./cmd/server

tidy:
	go mod tidy

check:
	test -z "$$(gofmt -l .)"
	go vet ./...
	go test -race ./...
	python3 -m compileall -q gdb/python

sandbox-image:
	docker build -t tcc-sandbox:dev .
	-docker compose -f ../docker-compose.yml exec -T redis redis-cli flushdb # trace velho é de outra imagem

.PHONY: run build tidy check sandbox-image
