COMPOSE         := docker compose
MIGRATIONS_DIR  := migrations
DB_DSN          ?= postgresql://postgres:secret@localhost:5432/appdb?sslmode=disable
GOOSE           := goose -dir $(MIGRATIONS_DIR) postgres "$(DB_DSN)"

.PHONY: help run build fmt vet tidy test lint up down logs ps \
        new-migration migrate-up migrate-down migrate-reset migrate-status

help:
	@echo "Common targets:"
	@echo "  make run             - run API locally (reads .env)"
	@echo "  make build           - build api binary into ./bin/"
	@echo "  make fmt             - gofmt -s -w + go vet"
	@echo "  make tidy            - go mod tidy"
	@echo "  make test            - go test ./... with -race"
	@echo "  make lint            - golangci-lint run"
	@echo "  make up              - docker compose up -d --build"
	@echo "  make down            - docker compose down"
	@echo "  make logs            - tail app logs"
	@echo "  make new-migration NAME=...  - create new goose migration"
	@echo "  make migrate-up      - apply migrations"
	@echo "  make migrate-down    - rollback last migration"
	@echo "  make migrate-status  - show migration status"

run:
	go run ./cmd/api/

build:
	go build -ldflags="-s -w" -o bin/api ./cmd/api/

fmt:
	gofmt -s -w .
	go vet ./...

tidy:
	go mod tidy

test:
	go test -race -count=1 ./...

lint:
	golangci-lint run ./...

up:
	$(COMPOSE) up -d --build

down:
	$(COMPOSE) down

ps:
	$(COMPOSE) ps

logs:
	$(COMPOSE) logs -f app

new-migration:
ifndef NAME
	$(error Usage: make new-migration NAME=your_migration_name)
endif
	$(GOOSE) create $(NAME) sql

migrate-up:
	$(GOOSE) up

migrate-down:
	$(GOOSE) down

migrate-reset:
	$(GOOSE) reset

migrate-status:
	$(GOOSE) status
