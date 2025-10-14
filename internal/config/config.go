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
}

type Auth struct {
	Issuer        string   `yaml:"issuer"`
	Audience      string   `yaml:"audience"`
	JWKSURL       string   `yaml:"jwks_url"`
	ClockSkewSecs int      `yaml:"clock_skew_secs"`
	AllowedAlgs   []string `yaml:"allowed_algs"`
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
}

func validate(c *Config) error {
	if c.App.Addr == "" {
		c.App.Addr = ":8800"
	}
	if c.App.WSOutboundQueue <= 0 {
		c.App.WSOutboundQueue = 64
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
