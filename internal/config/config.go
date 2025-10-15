package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

type App struct {
	Addr            string `yaml:"addr"`
	Env             string `yaml:"env"`
	WSOutboundQueue int    `yaml:"ws_outbound_queue"`
}

type Kafka struct {
    Brokers []string `yaml:"brokers"`
    Topic   string   `yaml:"topic"`
    // Optional consumer tuning (used primarily in prod)
    ConsumerMinBytes        int    `yaml:"consumer_min_bytes"`
    ConsumerMaxBytes        int    `yaml:"consumer_max_bytes"`
    ConsumerMaxWaitMs       int    `yaml:"consumer_max_wait_ms"`
    ConsumerCommitIntervalMs int   `yaml:"consumer_commit_interval_ms"`
    ConsumerStartAt         string `yaml:"consumer_start_at"` // "first" or "last"
    // Optional producer tuning
    ProducerBatchTimeoutMs  int    `yaml:"producer_batch_timeout_ms"`
}

type Auth struct {
    Issuer        string   `yaml:"issuer"`
    Audience      string   `yaml:"audience"`
    JWKSURL       string   `yaml:"jwks_url"`
    ClockSkewSecs int      `yaml:"clock_skew_secs"`
    AllowedAlgs   []string `yaml:"allowed_algs"`
    // Optional knobs with sane defaults to keep config minimal.
    JWKSRefreshIntervalSecs int `yaml:"jwks_refresh_interval_secs"`
    JWKSCacheTTLSecs        int `yaml:"jwks_cache_ttl_secs"`
    HTTPTimeoutSecs         int `yaml:"http_timeout_secs"`
}

type Config struct {
	App   App   `yaml:"app"`
	Kafka Kafka `yaml:"kafka"`
	Auth  Auth  `yaml:"auth"`
}

// Load reads YAML, applies env var overrides, and validates known fields only.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	dec.KnownFields(true)
	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse yaml: %w", err)
	}

	// env overrides (simple mapping; env wins)
	overrideEnv(&cfg)

	if err := validate(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func overrideEnv(c *Config) {
	// App
	if v := os.Getenv("APP_ADDR"); v != "" {
		c.App.Addr = v
	}
	if v := os.Getenv("APP_ENV"); v != "" {
		c.App.Env = v
	}
	if v := os.Getenv("WS_OUTBOUND_QUEUE"); v != "" {
		if n, err := atoi(v); err == nil {
			c.App.WSOutboundQueue = n
		}
	}

	// Kafka
	if v := os.Getenv("KAFKA_BROKERS"); v != "" {
		c.Kafka.Brokers = splitComma(v)
	}
	if v := os.Getenv("KAFKA_TOPIC"); v != "" {
		c.Kafka.Topic = v
	}

	// Auth
	if v := os.Getenv("AUTH_ISSUER"); v != "" {
		c.Auth.Issuer = v
	}
	if v := os.Getenv("AUTH_AUDIENCE"); v != "" {
		c.Auth.Audience = v
	}
	if v := os.Getenv("AUTH_JWKS_URL"); v != "" {
		c.Auth.JWKSURL = v
	}
    if v := os.Getenv("AUTH_CLOCK_SKEW_SECS"); v != "" {
        if n, err := atoi(v); err == nil {
            c.Auth.ClockSkewSecs = n
        }
    }
    if v := os.Getenv("AUTH_ALLOWED_ALGS"); v != "" {
        c.Auth.AllowedAlgs = splitComma(v)
    }
    if v := os.Getenv("AUTH_JWKS_REFRESH_INTERVAL_SECS"); v != "" {
        if n, err := atoi(v); err == nil {
            c.Auth.JWKSRefreshIntervalSecs = n
        }
    }
    if v := os.Getenv("AUTH_JWKS_CACHE_TTL_SECS"); v != "" {
        if n, err := atoi(v); err == nil {
            c.Auth.JWKSCacheTTLSecs = n
        }
    }
    if v := os.Getenv("AUTH_HTTP_TIMEOUT_SECS"); v != "" {
        if n, err := atoi(v); err == nil {
            c.Auth.HTTPTimeoutSecs = n
        }
    }
}

func validate(c *Config) error {
	if c.App.Addr == "" {
		c.App.Addr = ":8800"
	}
    if c.App.WSOutboundQueue <= 0 {
        c.App.WSOutboundQueue = 4
    }
    if len(c.Kafka.Brokers) == 0 {
        return errors.New("kafka.brokers required")
    }
	if c.Kafka.Topic == "" {
		return errors.New("kafka.topic required")
	}
	if c.Auth.Issuer == "" {
		return errors.New("auth.issuer required")
	}
	if c.Auth.Audience == "" {
		return errors.New("auth.audience required")
	}
	if c.Auth.JWKSURL == "" {
		return errors.New("auth.jwks_url required")
	}
	if c.Auth.ClockSkewSecs < 0 {
		c.Auth.ClockSkewSecs = 0
	}
    if len(c.Auth.AllowedAlgs) == 0 {
        c.Auth.AllowedAlgs = []string{"RS256"}
    }
    if c.Auth.JWKSRefreshIntervalSecs <= 0 {
        c.Auth.JWKSRefreshIntervalSecs = 60
    }
    if c.Auth.JWKSCacheTTLSecs <= 0 {
        c.Auth.JWKSCacheTTLSecs = 300
    }
    if c.Auth.HTTPTimeoutSecs <= 0 {
        c.Auth.HTTPTimeoutSecs = 5
    }
    // Prod-leaning defaults for consumer/producer tuning only in prod
    if c.App.Env == "prod" {
        if c.Kafka.ConsumerStartAt == "" { c.Kafka.ConsumerStartAt = "last" }
        if c.Kafka.ConsumerMinBytes <= 0 { c.Kafka.ConsumerMinBytes = 1 }
        if c.Kafka.ConsumerMaxBytes <= 0 { c.Kafka.ConsumerMaxBytes = 1 * 1024 * 1024 }
        if c.Kafka.ConsumerMaxWaitMs <= 0 { c.Kafka.ConsumerMaxWaitMs = 250 }
        if c.Kafka.ConsumerCommitIntervalMs <= 0 { c.Kafka.ConsumerCommitIntervalMs = 1000 }
        if c.Kafka.ProducerBatchTimeoutMs <= 0 { c.Kafka.ProducerBatchTimeoutMs = 250 }
    } else {
        if c.Kafka.ProducerBatchTimeoutMs <= 0 { c.Kafka.ProducerBatchTimeoutMs = 50 }
    }
    return nil
}

func (c Config) Redacted() Config {
	// Currently nothing secret in config; if adding tokens/passwords, blank them here.
	return c
}

func atoi(s string) (int, error) {
	var n int
	_, err := fmt.Sscanf(s, "%d", &n)
	if err != nil {
		return 0, err
	}
	return n, nil
}

func splitComma(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
