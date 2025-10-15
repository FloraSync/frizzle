Known Issues, TODOs, and Follow-ups

Scope: frizzle repo — tracking pragmatic next steps, test debt, and infra tweaks.

Status Summary
- Compose profiles unified; Keycloak + Kafka wired; E2E WS↔Kafka passes.
- JWT issuer aligned (localhost) with JWKS in-network; realm import supports ROPC + audience.
- WS now supports Kafka→WS streaming via per-connection consumer.

Known Issues
- WS echo still exists (client → server → echo) alongside Kafka→WS stream. It should be removed once WS consumer path is fully validated by tests and docs updated.
- Goroutine lifecycle: writer pump now respects context, but we should explicitly close the outbound channel and verify no goroutine leaks with a targeted test.
- Produce errors are currently swallowed in WS handler; add structured error logging and metrics counters (no PII) for failures.
- App image architecture is currently forced via compose args; parameterize for portability (e.g., `APP_PLATFORM`).
- Dev-only realms import relies on volume reset for changes; consider admin API bootstrap for idempotent updates.

Testing & Performance TODOs
- Add unit tests for:
  - Backpressure close on outbound overflow (exists).
  - Kafka→WS forwarding (added).
  - Read/write deadlines and ping/pong handling.
  - No goroutine leaks after WS close (race-safe).
- Integration tests:
  - Assert WS receives forwarded record (added); keep Kafka read assertion.
  - Add `/healthz` and `/readyz` assertions with timing windows.
  - Fuzz tests for WS frame parsing.

Dev Environment Sharing (Keycloak)
- Goal: Extract a reusable Keycloak dev compose for multi-service reuse.
- Approach:
  - In FloraSync `infra` repo, create `keycloak-compose.yml` with Keycloak + Postgres, realm import mounts, and a named network (e.g., `dev-shared`).
  - Compose v2+ supports `include`; both frizzle and the User Service can reference this file to share the same Keycloak instance in dev (must be idempotent).
  - Services opt-in by attaching to `dev-shared` and using `KEYCLOAK_URL=http://keycloak:8080`.
  - Provide `make keycloak-up/down` targets and document startup ordering.
  - Optional: add `kafka-compose.yml` in `infra` for shared Kafka if needed.

Checklist
- [ ] Remove WS echo path and update docs/tests accordingly
- [ ] Add structured error logs for produce failures
- [ ] Add goroutine leak test for handler close
- [ ] Parameterize app platform via `APP_PLATFORM`
- [ ] Extract `infra/keycloak-compose.yml` and docs for reuse
- [ ] Add health/readiness integration tests (HTTP)
- [ ] Add metrics assertions for critical paths (optional)

Questions
- Should we drop WS echo immediately, or keep it behind a temporary feature flag to ease migration while tests stabilize?
- Do you want a separate `infra/kafka-compose.yml`, or is Keycloak the only shared dependency across services for now?
- Any hard requirements for message ordering or delivery semantics (e.g., exactly-once vs at-least-once) for WS streaming that should influence consumer group behavior?
