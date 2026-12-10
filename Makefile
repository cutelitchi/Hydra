VERSION := v0.1.0

.PHONY: build build-linux run-manager run-agent docker-up docker-down test

build:
	@mkdir -p bin
	go build -o bin/hydra-agent ./cmd/hydra-agent
	go build -o bin/hydra-manager ./cmd/hydra-manager

build-linux:
	@mkdir -p bin
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/hydra-agent-linux-amd64 ./cmd/hydra-agent
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o bin/hydra-agent-linux-arm64 ./cmd/hydra-agent

docker-up:
	cd deploy && docker compose up -d

docker-down:
	cd deploy && docker compose down

run-manager:
	./bin/hydra-manager --listen :18080 --grafana-url http://127.0.0.1:3001

run-agent:
	./bin/hydra-agent --manager http://127.0.0.1:18080 --remote-write http://127.0.0.1:8428/api/v1/write --biz hydra-local --env dev

test:
	go test ./...
