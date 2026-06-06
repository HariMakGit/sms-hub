package config

import (
	"os"
	"strconv"
)

type Config struct {
	PulsarURL      string
	IngestTopic    string
	IngestSub      string
	FilteredTopic  string
	MaxConcurrency int
	HTTPAddr       string
}

func Load() *Config {
	return &Config{
		PulsarURL:      envOr("PULSAR_URL", "pulsar://localhost:6650"),
		IngestTopic:    envOr("INGEST_TOPIC", "persistent://public/default/ingest.smpp.raw"),
		IngestSub:      envOr("INGEST_SUBSCRIPTION", "sms-firewall"),
		FilteredTopic:  envOr("FILTERED_TOPIC", "persistent://public/default/sms.filtered"),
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
