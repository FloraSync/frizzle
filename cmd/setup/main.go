package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	ikafka "github.com/FloraSync/frizzle/v2/internal/kafka"
)

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envint(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func main() {
	var (
		brokersStr  string
		topic       string
		partitions  int
		replication int
		timeoutSec  int
		dryRun      bool
	)

	flag.StringVar(&brokersStr, "brokers", getenv("KAFKA_BROKERS", "localhost:9092"), "comma-separated list of Kafka brokers")
	flag.StringVar(&topic, "topic", getenv("KAFKA_TOPIC", "frizzle"), "Kafka topic to ensure exists")
	flag.IntVar(&partitions, "partitions", envint("KAFKA_PARTITIONS", 1), "number of partitions")
	flag.IntVar(&replication, "replication", envint("KAFKA_REPLICATION_FACTOR", 1), "replication factor")
	flag.IntVar(&timeoutSec, "timeout", envint("SETUP_TIMEOUT_SEC", 10), "dial timeout seconds")
	flag.BoolVar(&dryRun, "dry-run", false, "print what would happen without creating the topic")
	flag.Parse()

	if topic == "" {
		fmt.Fprintln(os.Stderr, "topic is required")
		os.Exit(2)
	}

	brokers := strings.Split(brokersStr, ",")
	if len(brokers) == 0 {
		fmt.Fprintln(os.Stderr, "no brokers provided")
		os.Exit(2)
	}

	fmt.Printf("kafka-setup: brokers=%v topic=%s partitions=%d replication=%d dryRun=%v\n", brokers, topic, partitions, replication, dryRun)

	if dryRun {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec)*time.Second)
	defer cancel()
	if err := ikafka.EnsureTopic(ctx, brokers, topic, partitions, replication); err != nil {
		fmt.Fprintln(os.Stderr, "ensure topic error:", err)
		os.Exit(1)
	}

	fmt.Println("topic ensured:", topic)
}
