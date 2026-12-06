# Developer entrypoints. Everything here also works as plain commands; see README.

SHELL := /bin/bash
COMPOSE := docker compose
TEST_DB ?= postgres://$(USER)@localhost:5432/iot_telemetry_test?sslmode=disable
API ?= http://localhost:$(shell grep -E '^BACKEND_PORT=' .env 2>/dev/null | cut -d= -f2 || echo 8080)

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show available targets
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[1m%-14s\033[0m %s\n", $$1, $$2}'

.PHONY: env
env: .env ## Create .env from the template if it is missing
.env:
	@cp .env.example .env
	@echo "created .env - set MQTT_NAMESPACE to something unique before starting"

.PHONY: up
up: env ## Build and start the full stack
	$(COMPOSE) up --build -d
	@echo "dashboard: http://localhost:$$(grep -E '^FRONTEND_PORT=' .env | cut -d= -f2)"
	@echo "api:       $(API)/api/v1/health"

.PHONY: down
down: ## Stop the stack (keeps the database volume)
	$(COMPOSE) down

.PHONY: clean
clean: ## Stop the stack and delete the database volume
	$(COMPOSE) down -v

.PHONY: logs
logs: ## Follow backend and simulator logs
	$(COMPOSE) logs -f backend simulator

.PHONY: ps
ps: ## Show container status
	$(COMPOSE) ps

.PHONY: test
test: test-backend test-simulator test-frontend ## Run every test suite

.PHONY: test-backend
test-backend: ## Backend unit tests; set TEST_DB to include the PostgreSQL suites
	cd backend && gofmt -l . && go vet ./... && TEST_DATABASE_URL="$(TEST_DB)" go test -race -count=1 ./...

.PHONY: test-simulator
test-simulator: ## Simulator tests
	cd simulator && gofmt -l . && go vet ./... && go test -race -count=1 ./...

.PHONY: test-frontend
test-frontend: ## Frontend typecheck, unit tests and production build
	cd frontend && npm run typecheck && npm test && npm run build

.PHONY: testdb
testdb: ## Create the local database used by the repository tests
	createdb iot_telemetry_test 2>/dev/null || echo "iot_telemetry_test already exists"

.PHONY: fmt
fmt: ## Format Go sources
	cd backend && gofmt -w .
	cd simulator && gofmt -w .

.PHONY: build
build: ## Build all container images
	$(COMPOSE) build

.PHONY: smoke
smoke: ## Check a running stack end to end
	@set -euo pipefail; \
	echo "health:"; \
	curl -fsS $(API)/api/v1/health | python3 -c "import json,sys; h=json.load(sys.stdin); print('  status', h['status'], '| mqtt', h['mqtt']['status'], '| ingested', h['ingest']['accepted'], '| dropped', h['mqtt']['dropped'])"; \
	echo "devices:"; \
	curl -fsS $(API)/api/v1/devices | python3 -c "import json,sys; d=json.load(sys.stdin)['data']; print('  summary', d['summary']); [print('  ', x['device_id'], x['status'], x['last_temperature_c'], x['last_humidity_pct']) for x in d['devices']]"; \
	first=$$(curl -fsS $(API)/api/v1/devices | python3 -c "import json,sys; d=json.load(sys.stdin)['data']['devices']; print(d[0]['device_id'] if d else '')"); \
	if [ -n "$$first" ]; then \
		echo "history ($$first):"; \
		curl -fsS "$(API)/api/v1/devices/$$first/telemetry" | python3 -c "import json,sys; d=json.load(sys.stdin)['data']; print('  readings', d['count'], 'window', d['from'], '->', d['to'])"; \
	else \
		echo "no devices yet - is the simulator running with the same MQTT_NAMESPACE?"; \
	fi
