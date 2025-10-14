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

	// Kafka producer
	writer := ikafka.NewWriter(cfg.Kafka.Brokers, cfg.Kafka.Topic)
	defer writer.Close()

	// Auth validator with MapKeyStore placeholder (JWKS wiring TBD)
	ks := iauth.NewMapKeyStore()
	// Note: In production, use a JWKS-backed keystore with periodic refresh.
	validator := iauth.NewValidator(cfg.Auth.Issuer, cfg.Auth.Audience, cfg.Auth.AllowedAlgs, time.Duration(cfg.Auth.ClockSkewSecs)*time.Second, ks)

	// WS handler
	wsh := iws.New(writer, cfg.App.WSOutboundQueue)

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

	fmt.Println("Server listening on", cfg.App.Addr)
	if err := http.ListenAndServe(cfg.App.Addr, srv.Handler()); err != nil {
		fmt.Println("server error:", err)
		os.Exit(1)
	}
}
