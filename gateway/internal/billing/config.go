package billing

import (
	"os"
	"strconv"
	"strings"
)

const (
	defaultBootstrapServers = "localhost:9092"
	defaultTopic            = "ark.billing.events"
)

// Config controls Kafka billing produce behavior.
type Config struct {
	Enabled          bool
	BootstrapServers []string
	Topic            string
	MaxRetries       int
}

// LoadConfigFromEnv reads billing producer settings from the environment.
func LoadConfigFromEnv() Config {
	cfg := Config{
		Enabled:          envBool("KAFKA_BILLING_ENABLED", true),
		BootstrapServers: splitCSV(envOrDefault("KAFKA_BOOTSTRAP_SERVERS", defaultBootstrapServers)),
		Topic:            envOrDefault("KAFKA_BILLING_TOPIC", defaultTopic),
		MaxRetries:       envInt("KAFKA_BILLING_MAX_RETRIES", 3),
	}
	if cfg.MaxRetries < 0 {
		cfg.MaxRetries = 0
	}
	return cfg
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return v
}

func envInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
