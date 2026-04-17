APP_NAME=lab

.PHONY: run run-backend build fmt test tidy db-up db-down migrate seed smoke-live-planning test-db-integration web-install web-dev web-build

run: run-backend

run-backend:
	./scripts/dev-backend.sh

build:
	go build -o ./bin/$(APP_NAME) ./cmd/$(APP_NAME)

fmt:
	go fmt ./...

test:
	go test ./...

tidy:
	go mod tidy

db-up:
	docker compose up -d postgres

db-down:
	docker compose down

migrate:
	@for file in $$(ls migrations/*.up.sql | sort); do \
		echo "applying $$file"; \
		if command -v psql >/dev/null 2>&1; then \
			psql "$$DATABASE_URL" -f "$$file"; \
		elif docker ps --format '{{.Names}}' | grep -qx autolab-postgres; then \
			docker exec -i autolab-postgres psql "$${DATABASE_URL:-postgres://lab:lab@localhost:5432/autolab?sslmode=disable}" -v ON_ERROR_STOP=1 -f - < "$$file"; \
		else \
			echo "psql not found and autolab-postgres container is not running"; \
			exit 1; \
		fi; \
	done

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

test-db-integration:
	AUTOLAB_RUN_DB_INTEGRATION=1 go test ./internal/integration -v $${TEST_ARGS}

web-install:
	cd web && npm install

web-dev:
	cd web && npm run dev

web-build:
	cd web && npm run build
