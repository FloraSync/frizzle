SHELL := /bin/bash

# Detect Docker Compose CLI (v2 plugin or v1 binary)
DC := $(shell if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then echo "docker compose"; \
    elif command -v docker-compose >/dev/null 2>&1; then echo "docker-compose"; else echo "docker compose"; fi)

# Optional compose profile (e.g., PROFILE=ci)
PROFILE ?=
PROFILE_FLAG := $(if $(PROFILE),--profile $(PROFILE),)

.PHONY: all bootstrap fmt vet lint test itest up down setup-topics build tidy

all: test

bootstrap: tidy

fmt:
	@echo "Formatting..."
	@gofmt -s -w .

vet:
	@echo "go vet..."
	@go vet ./...

lint:
	@echo "lint (placeholder; configure golangci-lint if desired)"

test:
	@echo "Running unit tests with race..."
	@go test ./... -race -cover

itest:
	@set -euo pipefail; \
	trap '$(DC) -f deployments/docker-compose.yml down -v' EXIT; \
	FILE=deployments/docker-compose.yml; \
	echo "Starting zookeeper..."; \
	$(DC) -f $$FILE up -d zookeeper; \
	echo "Waiting for zookeeper (health)..."; \
	for i in $$(seq 1 60); do \
	  status=$$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' zookeeper 2>/dev/null || echo none); \
	  if [ "$$status" = "healthy" ]; then echo "zookeeper healthy"; break; fi; \
	  sleep 2; \
	  if [ $$i -eq 60 ]; then echo "zookeeper not healthy"; exit 1; fi; \
	done; \
	echo "Starting kafka..."; \
	$(DC) -f $$FILE up -d kafka; \
	echo "Waiting for kafka (health)..."; \
	for i in $$(seq 1 60); do \
	  status=$$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' kafka 2>/dev/null || echo none); \
	  if [ "$$status" = "healthy" ]; then echo "kafka healthy"; break; fi; \
	  sleep 3; \
	  if [ $$i -eq 60 ]; then echo "kafka not healthy"; exit 1; fi; \
	done; \
	echo "Ensuring Kafka topic exists (frizzle)..."; \
	go run ./cmd/setup -brokers "localhost:29092" -topic "frizzle" -partitions 1 -replication 1 -timeout 30; \
	echo "Starting postgres..."; \
	$(DC) -f $$FILE up -d postgres; \
	echo "Waiting for postgres (health)..."; \
	for i in $$(seq 1 60); do \
	  status=$$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' keycloak-postgres 2>/dev/null || echo none); \
	  if [ "$$status" = "healthy" ]; then echo "postgres healthy"; break; fi; \
	  sleep 2; \
	  if [ $$i -eq 60 ]; then echo "postgres not healthy"; exit 1; fi; \
	done; \
	echo "Starting keycloak..."; \
	$(DC) -f $$FILE up -d keycloak; \
	echo "Waiting for Keycloak root (HTTP 200/3xx)..."; \
	for i in $$(seq 1 180); do \
	  code=$$(curl -s -o /dev/null -w "%{http_code}" http://localhost:8080/ || true); \
	  if [ "$$code" = "200" ] || [ "$$code" = "301" ] || [ "$$code" = "302" ] || [ "$$code" = "303" ] || [ "$$code" = "307" ] || [ "$$code" = "308" ]; then \
	    echo "keycloak root ready (HTTP $$code)"; break; \
	  fi; \
	  sleep 2; \
	  if [ $$i -eq 180 ]; then echo "keycloak root not ready"; exit 1; fi; \
	done; \
	echo "Building app (ci profile) with no cache..."; \
	$(DC) -f $$FILE --profile ci build --no-cache --pull app; \
	echo "Starting app (ci profile)..."; \
	$(DC) -f $$FILE --profile ci up -d app; \
	echo "Running integration tests..."; \
	go test -race -tags=integration ./itest -v

up:
	@echo "Bringing up stack via deployments/docker-compose.yml using: $(DC) $(PROFILE_FLAG)"
	@$(DC) -f deployments/docker-compose.yml $(PROFILE_FLAG) up -d --build

down:
	@echo "Tearing down stack via deployments/docker-compose.yml using: $(DC) $(PROFILE_FLAG)"
	@$(DC) -f deployments/docker-compose.yml $(PROFILE_FLAG) down -v

setup-topics:
	@bash scripts/setup.sh

build:
	@echo "Building binaries..."
	@go build -o bin/server ./cmd/server
	@go build -o bin/setup ./cmd/setup

tidy:
	@go mod tidy
