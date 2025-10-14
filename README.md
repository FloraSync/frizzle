# Frizzle - Lightweight Event Bus

## Overview
Frizzle is a minimalistic event bus designed to receive telemetry data and publish it to Kafka topics. The current development phase focuses on proving out JWT verification for secure data ingestion.

## Containerization Design

### Goals
1. Provide a consistent development environment
2. Support local Kafka integration
3. Enable future WebSocket to Kafka functionality
4. Maintain simplicity and scalability

### Directory Structure
```
.docker/
├── Dockerfile
├── docker-compose.yaml
└── .env
```

### Dockerfile
- Base image: Debian 12
- Includes:
  - Zsh with Oh-My-Zsh
  - Go 1.21+
  - Development tools (golangci-lint, delve)
  - Kafka client libraries
- Configured working directory
- Entrypoint setup

### docker-compose.yaml
Services:
- `frizzle`: Frizzle application
- `zookeeper`: Zookeeper service
- `kafka`: Kafka service (depends on Zookeeper)

### Environment Variables (.env)
- Kafka configuration (broker, topic)
- Application settings
- Development flags

### Future Compatibility
- Pre-installed Kafka client
- Environment variables for Kafka configuration
- Network setup for Kafka communication
- Volume mounts for development and testing

## Development Status
Refactor in progress to internal layering (auth, websocket, kafka, config, server). Basic endpoints implemented: `/healthz`, `/readyz`, `/ws` with bounded backpressure and Kafka publish interface.

## Running the Application
- Build: `make build`
- Run server locally: `CONFIG_PATH=configs/config.dev.yaml go run ./cmd/server`
- Setup Kafka topic: `make setup-topics`
- Unit tests: `make test`
- Health: `GET http://localhost:8800/healthz`
- Readiness: `GET http://localhost:8800/readyz`
- WebSocket: `GET ws://localhost:8800/ws` (Authorization: Bearer <JWT>)

## Realm Users

The following users are generated for the Realm:

- **admin-user:**
  - Username: `admin-user`
  - Email: `admin@frizzle.example`
  - Password: `admin123`
  - Role: `admin`
- **employee-user:**
  - Username: `employee-user`
  - Email: `employee@frizzle.example`
  - Password: `employee123`
  - Role: `employee`
- **customer-user:**
  - Username: `customer-user`
  - Email: `customer@frizzle.example`
  - Password: `customer123`
  - Role: `customer`
