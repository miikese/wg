GOCACHE := $(CURDIR)/.gocache
GOMODCACHE := $(CURDIR)/.gomodcache
GOPATH := $(CURDIR)/.gopath
export GOCACHE
export GOMODCACHE
export GOPATH

.PHONY: up down logs dev test vet fmt lint migrate migrate-down run bots

up:
	@if command -v docker >/dev/null 2>&1 && \
		docker compose version >/dev/null 2>&1 && \
		docker info >/dev/null 2>&1; then \
		docker compose up --build -d && \
		docker compose --profile tools run --rm migrate; \
	else \
		echo "docker compose not available, use: make dev"; \
	fi

dev:
	APP_ENV=development DEV_EMBEDDED_DEPS=true go run ./server/cmd/gateway

down:
	docker compose down

logs:
	docker compose logs -f server

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w $$(find server -name '*.go' -type f)

lint:
	@test -z "$$(gofmt -l $$(find server -name '*.go' -type f))" || (echo "gofmt required" && exit 1)
	go vet ./...
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run ./...; else echo "golangci-lint not installed; skipped"; fi

migrate:
	go run ./server/cmd/migrate

migrate-down:
	go run ./server/cmd/migrate -down

run:
	go run ./server/cmd/gateway

bots:
	go run ./server/cmd/bot
