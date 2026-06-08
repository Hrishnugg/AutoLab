APP_NAME=lab

.PHONY: run run-backend build fmt lint test ci tidy db-up db-down migrate migrate-audit seed setup-dev smoke-live-planning smoke-engineer2 engineer2-workspaces-size engineer2-workspaces-clean test-db-integration web-install web-dev web-build web-test web-lint web-e2e

run: run-backend

run-backend:
	./scripts/dev-backend.sh

build:
	go build -o ./bin/$(APP_NAME) ./cmd/$(APP_NAME)

fmt:
	go fmt ./...

lint:
	@echo "go vet..."
	@go vet ./...
	@echo "gofmt check..."
	@diff=$$(gofmt -l .); \
	if [ -n "$$diff" ]; then \
		echo "gofmt needs running on:"; echo "$$diff"; \
		exit 1; \
	fi

test:
	go test ./...

ci: fmt lint test web-lint web-test
	@echo "all CI checks passed"

tidy:
	go mod tidy

db-up:
	docker compose up -d postgres

db-down:
	docker compose down

migrate:
	@./scripts/migrate.sh apply

migrate-audit:
	@./scripts/migrate.sh audit

seed:
	@echo "Seeding dev fixtures (this TRUNCATEs operator tables)..."
	@if command -v psql >/dev/null 2>&1; then \
		psql "$${DATABASE_URL:-postgres://lab:lab@localhost:5432/autolab?sslmode=disable}" -v ON_ERROR_STOP=1 -f scripts/seed.sql; \
	elif docker ps --format '{{.Names}}' | grep -qx autolab-postgres; then \
		docker exec -i autolab-postgres psql "$${DATABASE_URL:-postgres://lab:lab@localhost:5432/autolab?sslmode=disable}" -v ON_ERROR_STOP=1 -f - < scripts/seed.sql; \
	else \
		echo "psql not found and autolab-postgres container is not running"; \
		exit 1; \
	fi

smoke-live-planning:
	python3 scripts/live_planning_smoke.py --base-url "$${AUTOLAB_BASE_URL:-http://localhost:8080}" $${SMOKE_ARGS}

smoke-engineer2:
	./scripts/smoke-engineer2.sh

engineer2-workspaces-size:
	@root="$${AUTOLAB_RESEARCH_ROOT:-$$HOME/research/autolab}"; \
	if [ ! -d "$$root" ]; then \
		echo "research root not found: $$root"; \
		exit 0; \
	fi; \
	find "$$root" -mindepth 2 -maxdepth 2 -type d -exec du -sh {} + 2>/dev/null | sort -h || true

engineer2-workspaces-clean:
	@root="$${AUTOLAB_RESEARCH_ROOT:-$$HOME/research/autolab}"; \
	if [ ! -d "$$root" ]; then \
		echo "research root not found: $$root"; \
		exit 0; \
	fi; \
	find "$$root" -type d -name '.venv' -mtime +30 -prune -exec rm -rf {} + || true

test-db-integration:
	AUTOLAB_RUN_DB_INTEGRATION=1 go test ./internal/integration -v $${TEST_ARGS}

web-install:
	cd web && npm install

web-dev:
	cd web && npm run dev

web-build:
	cd web && npm run build

web-test:
	cd web && npx vitest run

web-lint:
	cd web && npm run lint

# End-to-end smoke tests. Requires a live stack (make db-up + migrate + seed +
# run + web-dev) and Chromium installed (cd web && npx playwright install chromium).
# CI runs these via .github/workflows/e2e.yml, not via `make ci`.
web-e2e:
	cd web && npm run e2e

setup-dev:
	@bash scripts/setup-dev.sh
