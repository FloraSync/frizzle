# Architecture (draft)

- `internal/auth`: JWT validation against JWKS (pluggable keystore), auth middleware. No Kafka/WS imports.
- `internal/websocket`: WS handler with bounded outbound buffer, ping/pong, deadlines; accepts a `Publisher` interface for Kafka writes.
- `internal/kafka`: Producer/consumer wrappers using `segmentio/kafka-go`; context-aware; readiness and topic ensure helpers.
- `internal/config`: YAML + env precedence loader with unknown field rejection and redaction hook.
- `internal/server`: HTTP server wiring only; routes: `/healthz`, `/readyz`, `/ws`.
- `pkg/logger`: logging facade (to be upgraded to structured logs with fields as per AGENTS.md).
- `cmd/server`: main wiring binary.
- `cmd/setup`: topic setup utility.

This aligns with the repo boundaries in AGENTS.md and keeps dependencies flowing inward with interfaces for test doubles.
