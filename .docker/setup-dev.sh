#!/bin/bash

echo "Waiting for Kafka to be ready..."
KAFKA_TOPICS_BIN="kafka-topics.sh"
if command -v /opt/bitnami/kafka/bin/kafka-topics.sh >/dev/null 2>&1; then
  KAFKA_TOPICS_BIN=/opt/bitnami/kafka/bin/kafka-topics.sh
elif command -v kafka-topics >/dev/null 2>&1; then
  KAFKA_TOPICS_BIN=kafka-topics
fi

while ! "$KAFKA_TOPICS_BIN" --bootstrap-server kafka:9092 --list >/dev/null 2>&1; do
    sleep 5
done

echo "Creating authn topic..."
"$KAFKA_TOPICS_BIN" --bootstrap-server kafka:9092 --create --if-not-exists \
    --topic authn \
    --partitions 3 \
    --replication-factor 1

echo "Verifying topic creation..."
"$KAFKA_TOPICS_BIN" --bootstrap-server kafka:9092 --describe --topic authn
