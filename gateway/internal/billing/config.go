package billing

import (
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBootstrapServers = "localhost:9092"
	defaultTopic            = "ark.billing.events"
	defaultWorkers          = 4
	defaultQueueSize        = 1024
	defaultShutdownTimeout  = 5 * time.Second
)

// Config controls Kafka billing produce behavior.
type Config struct {
	Enabled          bool
	BootstrapServers []string
	Topic            string
	MaxRetries       int
	Workers          int
	QueueSize        int
	ShutdownTimeout  time.Duration
}

// LoadConfigFromEnv reads billing producer settings from the environment.
func LoadConfigFromEnv() Config {
	cfg := Config{
		Enabled:          envBool("KAFKA_BILLING_ENABLED", true),
		BootstrapServers: splitCSV(envOrDefault("KAFKA_BOOTSTRAP_SERVERS", defaultBootstrapServers)),
		Topic:            envOrDefault("KAFKA_BILLING_TOPIC", defaultTopic),
		MaxRetries:       envInt("KAFKA_BILLING_MAX_RETRIES", 3),
		Workers:          envInt("KAFKA_BILLING_WORKERS", defaultWorkers),
		QueueSize:        envInt("KAFKA_BILLING_QUEUE_SIZE", defaultQueueSize),
		ShutdownTimeout:  time.Duration(envInt("KAFKA_BILLING_SHUTDOWN_TIMEOUT_MS", int(defaultShutdownTimeout/time.Millisecond))) * time.Millisecond,
	}
	if cfg.MaxRetries < 0 {
		cfg.MaxRetries = 0
	}
	if cfg.Workers <= 0 {
		cfg.Workers = defaultWorkers
	}
	if cfg.QueueSize <= 0 {
		cfg.QueueSize = defaultQueueSize
	}
	if cfg.ShutdownTimeout <= 0 {
		cfg.ShutdownTimeout = defaultShutdownTimeout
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
