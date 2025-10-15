package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTempConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "cfg.yaml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}
	return p
}

func TestLoad_ConfigAndEnvPrecedence(t *testing.T) {
    yaml := `
app:
  addr: ":9000"
  env: dev
  ws_outbound_queue: 32
kafka:
  brokers: ["b1:9092"]
  topic: "t1"
auth:
  issuer: "iss"
  audience: "aud"
  jwks_url: "http://kc/realms/x/protocol/openid-connect/certs"
  clock_skew_secs: 5
  allowed_algs: ["RS256"]
`
    path := writeTempConfig(t, yaml)

    t.Setenv("APP_ADDR", ":1234")
    t.Setenv("KAFKA_BROKERS", "b2:9092,b3:9092")
    t.Setenv("AUTH_CLOCK_SKEW_SECS", "10")
    // New JWKS-related overrides
    t.Setenv("AUTH_JWKS_REFRESH_INTERVAL_SECS", "77")
    t.Setenv("AUTH_JWKS_CACHE_TTL_SECS", "444")
    t.Setenv("AUTH_HTTP_TIMEOUT_SECS", "9")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if cfg.App.Addr != ":1234" {
		t.Fatalf("addr override failed: %q", cfg.App.Addr)
	}
	if len(cfg.Kafka.Brokers) != 2 {
		t.Fatalf("brokers override failed: %v", cfg.Kafka.Brokers)
	}
    if cfg.Auth.ClockSkewSecs != 10 {
        t.Fatalf("skew override failed: %d", cfg.Auth.ClockSkewSecs)
    }
    if cfg.Auth.JWKSRefreshIntervalSecs != 77 {
        t.Fatalf("jwks refresh secs override failed: %d", cfg.Auth.JWKSRefreshIntervalSecs)
    }
    if cfg.Auth.JWKSCacheTTLSecs != 444 {
        t.Fatalf("jwks cache ttl secs override failed: %d", cfg.Auth.JWKSCacheTTLSecs)
    }
    if cfg.Auth.HTTPTimeoutSecs != 9 {
        t.Fatalf("auth http timeout secs override failed: %d", cfg.Auth.HTTPTimeoutSecs)
    }
}

func TestLoad_UnknownFieldsRejected(t *testing.T) {
	yaml := `
app:
  addr: ":9000"
  env: dev
  unknown_field: true
kafka:
  brokers: ["b1:9092"]
  topic: "t1"
auth:
  issuer: "iss"
  audience: "aud"
  jwks_url: "http://kc/realms/x/protocol/openid-connect/certs"
`
	path := writeTempConfig(t, yaml)
	if _, err := Load(path); err == nil {
		t.Fatalf("expected error for unknown fields, got nil")
	}
}

func TestLoad_DefaultsForJWKSParams(t *testing.T) {
    yaml := `
app:
  addr: ":9000"
  env: dev
kafka:
  brokers: ["b1:9092"]
  topic: "t1"
auth:
  issuer: "iss"
  audience: "aud"
  jwks_url: "http://kc/realms/x/protocol/openid-connect/certs"
`
    path := writeTempConfig(t, yaml)
    cfg, err := Load(path)
    if err != nil {
        t.Fatalf("load: %v", err)
    }
    if cfg.Auth.JWKSRefreshIntervalSecs != 60 {
        t.Fatalf("expected default refresh 60s, got %d", cfg.Auth.JWKSRefreshIntervalSecs)
    }
    if cfg.Auth.JWKSCacheTTLSecs != 300 {
        t.Fatalf("expected default cache ttl 300s, got %d", cfg.Auth.JWKSCacheTTLSecs)
    }
    if cfg.Auth.HTTPTimeoutSecs != 5 {
        t.Fatalf("expected default http timeout 5s, got %d", cfg.Auth.HTTPTimeoutSecs)
    }
}
