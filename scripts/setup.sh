#!/usr/bin/env bash
set -euo pipefail

# Setup Kafka topics using the setup CLI.

# Load .env if present
if [[ -f .env ]]; then
  # shellcheck disable=SC2046
  export $(grep -v '^#' .env | xargs -I{} echo {})
fi

BROKERS="${KAFKA_BROKERS:-localhost:9092}"
TOPIC="${KAFKA_TOPIC:-frizzle}"
PARTITIONS="${KAFKA_PARTITIONS:-1}"
REPLICATION="${KAFKA_REPLICATION_FACTOR:-1}"
TIMEOUT="${SETUP_TIMEOUT_SEC:-10}"

echo "Running topic setup: brokers=$BROKERS topic=$TOPIC partitions=$PARTITIONS replication=$REPLICATION"
GOFLAGS="${GOFLAGS:-}"

exec go run $GOFLAGS ./cmd/setup \
  -brokers "$BROKERS" \
  -topic "$TOPIC" \
  -partitions "$PARTITIONS" \
  -replication "$REPLICATION" \
  -timeout "$TIMEOUT"

