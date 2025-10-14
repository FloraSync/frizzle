SHELL := /bin/bash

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
	@echo "Integration tests placeholder (bring up compose, run tests)"

up:
	@echo "Compose up (placeholder). See deployments/docker-compose.yml"

down:
	@echo "Compose down (placeholder). See deployments/docker-compose.yml"

setup-topics:
	@bash scripts/setup.sh

build:
	@echo "Building binaries..."
	@go build -o bin/server ./cmd/server
	@go build -o bin/setup ./cmd/setup

tidy:
	@go mod tidy

