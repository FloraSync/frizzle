# AGENTS.md

> Single-source policy for how autonomous agents must perform work in the **frizzle** repository. This is a **declarative contract**—not a tutorial. If a rule conflicts with your preferences, **this file wins**.

---

## 1) Purpose & Scope

- **Goal:** Provide a secure, TDD-first, idiomatic Go service that verifies Keycloak JWTs, upgrades to WebSocket, and duplexes messages to/from Kafka.
- **Applicability:** These rules govern **all changes** (code, docs, configs, CI, containers) within this repo and any subpackages in its tree.

---

## 2) Non-Negotiable Directives

1. **Robots ship code; humans open PRs.**  
   Agents MUST submit changes via PRs gated by tests and policy checks in this file.
2. **TDD is mandatory.**  
   For any new or changed behavior, tests MUST be authored/updated before implementation lands.
3. **Effective Go compliance.**  
   Code MUST conform to “Effective Go.” Deviations MUST be called out and fixed in the PR.
4. **No panics in request paths.**  
   Handlers/goroutines fail with explicit errors; a recover middleware MUST exist.
5. **Security first.**  
   JWTs verified against Keycloak via JWKS; secrets NEVER logged; PII minimized.
6. **Determinism.**  
   Builds/tests/integration MUST be reproducible locally (devcontainer) and in CI (Compose).
7. **Observability.**  
   Structured logs + metrics hooks included with behavioral changes.
8. **Small, reviewable changes.**  
   Narrow scope PRs with updated docs when user-visible behavior changes.

---

## 3) System Contract (What you must build/enforce)

- **Auth:** Verify `Authorization: Bearer <JWT>` using `github.com/golang-jwt/jwt/v5` against Keycloak (validate `iss`, `aud`, `exp`; allow bounded clock skew).
- **WebSocket:** On valid auth, upgrade via `github.com/gorilla/websocket`; maintain full-duplex read/write loops with deadlines, ping/pong, and **bounded** channels.
- **Kafka:** Use `github.com/segmentio/kafka-go` to publish client → topic and stream topic → client. Consumer groups MUST honor context cancellation and backoff.
- **IDs:** Default message keys via `github.com/google/uuid` when key not provided.
- **Infra (local):** Docker Compose provides app (Go), Postgres, Kafka, ZooKeeper, a ZooKeeper GUI, and a **dev-only** setup container responsible for topics/materialization.
- **Config:** YAML + env with env precedence. Unknown fields rejected. Secrets redacted in startup logs.

---

## 4) Repository Boundaries (Ownership & Allowed Couplings)

- `internal/auth` — JWT, Keycloak client, auth middleware. **No Kafka or WS imports.**
- `internal/websocket` — WS handler, client, pool. **No Keycloak or DB calls.** Accepts an **interface** for publishing/consuming.
- `internal/kafka` — Producer/consumer/config. **No HTTP or WS.** Use `context.Context` per call.
- `internal/server` — HTTP server + routes. **Only wires** modules; no business logic.
- `internal/config` — Load/validate config; provides typed `Config`.
- `pkg/logger` — Structured logging facade. **MUST NOT** import application packages.

> Agents MUST reject PRs that violate these boundaries.

---

## 5) Development Environment Contract

- **Devcontainer is canonical.**
  - Go 1.22+, `make`, `git`, Docker-in-Docker, Kafka clients (e.g., kcat).
  - On open: `make bootstrap && make test` MUST pass.
  - Detect environment (container vs host):
    - One-liner (container vs host): `if [ -f /.dockerenv ] || [ -f /.containerenv ]; then echo container; else echo host; fi`
    - One-liner (frizzle devcontainer): `if [ -f /.dockerenv ] && [ -d /app/.git ]; then echo frizzle devcontainer; else echo not frizzle; fi`
- **Required `make` targets:**
  - `bootstrap`, `fmt`, `vet`, `lint`, `test` (with `-race`), `itest` (Compose up + integration tests), `up`, `down`, `setup-topics`, `build`.
- **Modules:** Single `go.mod` at repo root; versions pinned to pass vet/staticcheck with **no** ignores.

> Agents MUST repair devcontainer/Makefile if these guarantees fail.

---

## 6) Testing Policy (Authoritative)

- **Coverage gates:**  
  **Global ≥ 80%**, and **critical paths ≥ 90%** (auth, WS pumps, Kafka I/O).
- **Styles:**  
  Table-driven for pure functions; fuzz tests for message/frame parsing; race detector (`-race`) in unit suite.
- **Integration:**  
  Tests run against the Compose stack and MUST block on healthchecks before exercising endpoints.
- **Test doubles:**  
  Kafka/WS expose small interfaces; inject fakes in unit tests; use real services for integration.
- **Flake policy:**  
  Nondeterministic tests MUST be fixed or quarantined prior to merge.

---

## 7) CI Gates (Blockers)

A PR MUST NOT merge unless all pass:

1. **Static:** `gofmt -s`, `go vet`, `staticcheck`, and `go mod tidy` produces no diff.
2. **Unit:** `go test ./... -race -cover` with coverage thresholds.
3. **Integration:** Compose boots; end-to-end WS ↔ Kafka round-trip test passes.
4. **Security:** No plaintext secrets; JWT/JWKS verification enforced; deps scanned (if configured).
5. **Docs:** `README.md` quickstart and `docs/api.md` match public endpoints and message schemas.
6. **Devcontainer:** `postCreate` command completes on CI image.

> Agents MUST add/repair CI to enforce these gates if missing.

---

## 8) API & Behavior Contract (served by `internal/server`)

- **`GET /healthz`** → `200 {"status":"ok"}` (liveness only).
- **`GET /readyz`** → checks JWKS cache warm + Kafka connectivity; non-200 if not ready.
- **`GET /ws`** (auth required) → upgrades to WebSocket.

  **Client → Server**  
  JSON: `{ "key": "<uuid|optional>", "value": "<opaque string|bytes base64>" }` → produced to `KAFKA_TOPIC`.

  **Server → Client**  
  Forwarded Kafka records: `{ "topic": "...", "partition": n, "offset": n, "key": "...", "value": "..." }`.

  **Backpressure**  
  If outbound buffer overflows, server closes with **1008** and reason `"backpressure"`.

  **Timeouts**  
  Read & write deadlines enforced; ping/pong enabled.

> Agents MUST reject changes that alter these behaviors without updating **tests and docs** in the same PR.

---

## 9) Security Requirements

- **JWT/JWKS:** Validate `iss`, `aud`, `exp`; bounded clock skew allowed. JWKS cached with periodic refresh; network failures **fail closed**.
- **Least logging:** Tokens/secrets NEVER logged; sensitive config redacted.
- **Transport:** HTTPS required for WS in prod (TLS terminator acceptable). Dev may allow HTTP.
- **AuthZ envelope:** Handlers MUST accept user context (`sub`, `roles`) for future authorization, even if currently permissive.

---

## 10) Observability Requirements

- **Structured logs** via `pkg/logger` with: `ts, level, msg, request_id, user_sub, topic, partition, offset, latency_ms, err`.
- **Metrics (Prometheus-ready):** HTTP latency histogram, WS connection gauge, Kafka produce/consume counters, error counters.
- **Correlation:** Propagate request IDs from HTTP through Kafka produce calls when available.

> Agents MUST add missing fields when new behaviors are introduced.

---

## 11) Configuration Contract

- **Source:** YAML under `configs/` + env vars; env overrides YAML.
- **Validation:** Process aborts on invalid/missing required fields with clear errors.
- **Redaction:** Any logged `Config` MUST redact secrets (tokens, passwords).
- **Dev vs Prod:**
  - Topic auto-create allowed only in `dev`.
  - Debug logging allowed only in `dev`.

---

## 12) Error-Handling Policy

- **Handlers return errors** up the stack; no silent failures.
- **Wrap errors** with context via `%w`.
- **Client errors** are JSON: `{"error":"<reason>"}`; never leak internals.
- **WS close** uses proper close codes and reasons.

---

## 13) Performance & Resource Policy

- **Bounded channels** for WS outbound queues; size configurable.
- **Kafka producer** batching/timeouts configurable; MUST honor `context.Context`.
- **Goroutine lifecycle** MUST be test-verifiable; no leaks after WS close.
- **Postgres** exists in Compose but is out-of-path; avoid dead code touching it.

---

## 14) Allowed Libraries (Authoritative)

- Auth: `github.com/golang-jwt/jwt/v5`
- WS: `github.com/gorilla/websocket`
- Kafka: `github.com/segmentio/kafka-go`
- UUID: `github.com/google/uuid`
- Logging: project `pkg/logger` (may wrap stdlib `slog` or zap)

> Additions require PR updating this section with supportability rationale.

---

## 15) Documentation Requirements

- **`docs/architecture.md`** mirrors runtime flow (Auth → WS → Kafka) with diagrams or sequence text kept current.
- **`docs/api.md`** contains live examples (compile or exercised by tests).
- **README quickstart** MUST be runnable end-to-end: devcontainer open → `make up` → `make setup-topics` → E2E test succeeds.

> Agents MUST block merges if doc drift is detected.

---

## 16) PR Checklist (Agents Enforce)

- [ ] Tests written first; all pass locally & in CI (`-race` included)
- [ ] Coverage thresholds met (global & critical paths)
- [ ] `fmt`, `vet`, `staticcheck`, `go mod tidy` clean (no diff)
- [ ] Devcontainer builds; `postCreate` passes
- [ ] Docs updated (architecture/api/README)
- [ ] No secrets/tokens in code, tests, or logs
- [ ] Effective Go compliance verified
- [ ] Module boundaries respected

---

## 17) Autonomy & Escalation

- Agents MAY directly modify code/tests/CI/docs within the contracts above.
- If requirements conflict (e.g., performance vs readability), agents MUST open a short RFC issue and proceed only after this file or a maintainer comment (linked in the PR) updates policy.

---

## 18) Deviation & Waiver Protocol

All deviations MUST be documented in the PR with:

- **Why** (constraint, bug, emergency)
- **Scope & Duration** (time-boxed)
- **Rollback/Follow-up** tasks

> Waivers expire automatically at the next release unless renewed with justification.

---

## 19) Definition of Done

A change is **Done** when:

- All CI gates pass; coverage gates met; no flake retries.
- Behavior proven in integration tests against Compose.
- Docs current; devcontainer & Makefile succeed end-to-end.
- Logs/metrics for new paths exist.
- Reviewers confirm Effective Go and module boundaries.

---

## 20) Agent Read Path & Precedence

- Place this file at repo root. Subprojects MAY include nested `AGENTS.md`; the **nearest** file governs that subpath.
- Agents SHOULD run the commands and checks listed here as part of their workflow (tests, linters, CI parity).

---

Keep it tight, testable, and idiomatic. **If it isn’t in a test, it isn’t real.**
