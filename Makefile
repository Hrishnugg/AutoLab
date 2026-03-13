APP_NAME=lab

.PHONY: run build fmt test tidy db-up db-down migrate

run:
	go run ./cmd/$(APP_NAME)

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
		psql "$$DATABASE_URL" -f "$$file"; \
	done
