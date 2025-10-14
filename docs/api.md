# API (draft)

- `GET /healthz` → 200 `{"status":"ok"}`
- `GET /readyz` → readiness checks for JWKS cache + Kafka connectivity; non-200 if not ready
- `GET /ws` (auth required) → upgrades to WebSocket
  - Client → Server: `{ "key": "<uuid|optional>", "value": "<opaque string|bytes base64>" }`
  - Server → Client: `{ "topic": "...", "partition": n, "offset": n, "key": "...", "value": "..." }`
  - Backpressure: if outbound buffer overflows, server closes with 1008 and reason `"backpressure"`
  - Timeouts: read/write deadlines enforced; ping/pong enabled

Note: This draft matches the contract in AGENTS.md; parts of JWKS and Kafka streaming will be extended in follow-on PRs.
