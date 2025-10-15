package main

import (
    "context"
    "fmt"
    "net/http"
    "os"
    "time"

    iauth "github.com/FloraSync/frizzle/v2/internal/auth"
    "github.com/FloraSync/frizzle/v2/internal/config"
    ikafka "github.com/FloraSync/frizzle/v2/internal/kafka"
    iserver "github.com/FloraSync/frizzle/v2/internal/server"
    iws "github.com/FloraSync/frizzle/v2/internal/websocket"
    "github.com/FloraSync/frizzle/v2/pkg/logger"
    "github.com/google/uuid"
)

func main() {
	cfgPath := os.Getenv("CONFIG_PATH")
	if cfgPath == "" {
		cfgPath = "configs/config.yaml"
	}

    cfg, err := config.Load(cfgPath)
    if err != nil {
        fmt.Println("config error:", err)
        os.Exit(1)
    }
    log := logger.New()

    // Kafka producer
    writer := ikafka.NewWriterWithOptions(cfg.Kafka.Brokers, cfg.Kafka.Topic, time.Duration(cfg.Kafka.ProducerBatchTimeoutMs)*time.Millisecond)
	defer writer.Close()

    // Auth validator with JWKS-backed keystore and periodic refresh
    jwksClient := &http.Client{Timeout: time.Duration(cfg.Auth.HTTPTimeoutSecs) * time.Second}
    ks := iauth.NewJWKSCache(
        context.Background(),
        cfg.Auth.JWKSURL,
        jwksClient,
        time.Duration(cfg.Auth.JWKSRefreshIntervalSecs)*time.Second,
        time.Duration(cfg.Auth.JWKSCacheTTLSecs)*time.Second,
    )
    defer ks.Close()
    validator := iauth.NewValidator(cfg.Auth.Issuer, cfg.Auth.Audience, cfg.Auth.AllowedAlgs, time.Duration(cfg.Auth.ClockSkewSecs)*time.Second, ks)

    // WS handler with Kafka consumer (unique group per-connection)
    wsh := iws.New(writer, cfg.App.WSOutboundQueue)
    wsh.ConsumerF = func() iws.Consumer {
        gid := uuid.NewString()
        // Use prod tuning only when configured
        var r *ikafka.Reader
        if cfg.Kafka.ConsumerStartAt != "" || cfg.Kafka.ConsumerMinBytes > 0 || cfg.Kafka.ConsumerMaxBytes > 0 || cfg.Kafka.ConsumerMaxWaitMs > 0 || cfg.Kafka.ConsumerCommitIntervalMs > 0 {
            opts := ikafka.ReaderOptions{}
            if cfg.Kafka.ConsumerMinBytes > 0 { opts.MinBytes = cfg.Kafka.ConsumerMinBytes }
            if cfg.Kafka.ConsumerMaxBytes > 0 { opts.MaxBytes = cfg.Kafka.ConsumerMaxBytes }
            if cfg.Kafka.ConsumerMaxWaitMs > 0 { opts.MaxWait = time.Duration(cfg.Kafka.ConsumerMaxWaitMs) * time.Millisecond }
            if cfg.Kafka.ConsumerCommitIntervalMs > 0 { opts.CommitInterval = time.Duration(cfg.Kafka.ConsumerCommitIntervalMs) * time.Millisecond }
            switch cfg.Kafka.ConsumerStartAt {
            case "first": opts.StartOffset = ikafka.FirstOffset
            case "last": opts.StartOffset = ikafka.LastOffset
            }
            r = ikafka.NewReaderWithOptions(cfg.Kafka.Brokers, gid, []string{cfg.Kafka.Topic}, opts)
        } else {
            r = ikafka.NewReader(cfg.Kafka.Brokers, gid, []string{cfg.Kafka.Topic})
        }
        return &kafkaWSConsumer{r: r}
    }

	srv := iserver.NewHTTPServer()
	srv.Handle("/healthz", iserver.HealthzHandler())
	// Readiness checks
	srv.Handle("/readyz", iserver.ReadyzHandler(
		func() bool { return ks.Ready(context.Background()) },
		func() bool {
			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			defer cancel()
			return ikafka.Ready(ctx, cfg.Kafka.Brokers)
		},
	))

	// Authenticated WS endpoint
	srv.Handle("/ws", validator.Middleware(wsh))

    log.Info("server_listen", "addr", cfg.App.Addr)
    if err := http.ListenAndServe(cfg.App.Addr, srv.Handler()); err != nil {
        log.Error("server_error", "err", err.Error())
        os.Exit(1)
    }
}

// kafkaWSConsumer adapts internal/kafka.Reader to websocket.Consumer.
type kafkaWSConsumer struct { r *ikafka.Reader }

func (c *kafkaWSConsumer) Consume(ctx context.Context, out chan<- iws.Message) error {
    ch := make(chan ikafka.Message, 64)
    go func() { _ = c.r.Consume(ctx, ch) }()
    for {
        select {
        case <-ctx.Done():
            return ctx.Err()
        case m, ok := <-ch:
            if !ok { return nil }
            out <- iws.Message{
                Topic: m.Topic, Partition: m.Partition, Offset: m.Offset,
                Key: string(m.Key), Value: string(m.Value),
            }
        }
    }
}
func (c *kafkaWSConsumer) Close() error { return c.r.Close() }
