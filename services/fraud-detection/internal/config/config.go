package config

import (
	"os"
	"strconv"
)

// Config holds all runtime configuration for the fraud-detection service.
type Config struct {
	PulsarURL      string
	IngestTopic    string
	IngestSub      string
	DecisionsTopic string
	ValkeyAddr     string
	VelocityLimit  int
	PumpingLimit   int
	MaxConcurrency int
	HTTPAddr       string
}

// Load reads configuration from environment variables, falling back to sensible defaults.
func Load() *Config {
	return &Config{
		PulsarURL:      envOr("PULSAR_URL", "pulsar://localhost:6650"),
		IngestTopic:    envOr("INGEST_TOPIC", "persistent://public/default/ingest.smpp.raw"),
		IngestSub:      envOr("INGEST_SUBSCRIPTION", "fraud-detection"),
		DecisionsTopic: envOr("DECISIONS_TOPIC", "persistent://public/default/fraud.decisions"),
		ValkeyAddr:     envOr("VALKEY_ADDR", "valkey:6379"),
		VelocityLimit:  envInt("VELOCITY_LIMIT", 1000),
		PumpingLimit:   envInt("PUMPING_LIMIT", 500),
		MaxConcurrency: envInt("MAX_CONCURRENCY", 20),
		HTTPAddr:       envOr("HTTP_ADDR", ":8080"),
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
