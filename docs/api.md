# API (draft)

- `GET /healthz` → 200 `{"status":"ok"}`
- `GET /readyz` → readiness checks for JWKS cache + Kafka connectivity; non-200 if not ready. JWKS must be warmed (initial fetch succeeds) and not expired (default TTL 5m).
- `GET /ws` (auth required) → upgrades to WebSocket
  - Client → Server: `{ "key": "<uuid|optional>", "value": "<opaque string|bytes base64>" }`
  - Server → Client: `{ "topic": "...", "partition": n, "offset": n, "key": "...", "value": "..." }`
  - Limits: value hard limit 512KB (close 1009 `"message_too_big"`); warn >64KB
  - Backpressure: if outbound buffer overflows, server closes with 1008 and reason `"backpressure"`
  - Buffering: default outbound queue is 4 messages (configurable via `app.ws_outbound_queue`)
  - Timeouts: read/write deadlines enforced; ping/pong enabled

Note: This draft matches the contract in AGENTS.md; parts of JWKS and Kafka streaming will be extended in follow-on PRs.
