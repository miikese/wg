GOCACHE := $(CURDIR)/.gocache
GOMODCACHE := $(CURDIR)/.gomodcache
GOPATH := $(CURDIR)/.gopath
export GOCACHE
export GOMODCACHE
export GOPATH

.PHONY: up down logs dev test vet fmt lint migrate migrate-down run bots client-test client-live-test client-lint security-check launch-test browser-test browser-smoke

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

client-test:
	python3 client/tools/check.py

client-live-test:
	python3 client/tools/live_check.py

client-lint:
	python3 client/tools/lint.py

security-check:
	GOTOOLCHAIN=$$(go env GOVERSION) go run golang.org/x/vuln/cmd/govulncheck@v1.1.4 ./...

launch-test:
	python3 deploy/load_test.py

browser-test:
	node --test --test-concurrency=1 server/internal/launcher/tests/model.test.mjs server/internal/launcher/web/play/tests/*.test.mjs
	node --check server/internal/launcher/web/play/app.js
	node --check server/internal/launcher/web/play/match.js
	node --check server/internal/launcher/web/play/render.js

browser-smoke:
	node server/internal/launcher/tests/smoke.mjs

.PHONY: native-build
native-build:
	python3 client/tools/build_native.py $(or $(PLATFORM),all)
