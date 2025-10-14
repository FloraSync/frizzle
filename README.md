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
Current focus: JWT verification implementation
Next phase: WebSocket to Kafka message publishing

## Running the Application
1. Set up environment variables in `.env`
2. Start services: `docker-compose up`
3. Access application at `http://localhost:8080`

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
