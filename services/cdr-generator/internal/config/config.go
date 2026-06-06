package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	PulsarURL      string
	IngestTopic    string
	DLRTopic       string
	IngestSub      string
	DLRSub         string
	DatabaseDSN    string
	MaxConcurrency int
	HTTPAddr       string
}

func Load() (*Config, error) {
	cfg := &Config{
		PulsarURL:      getEnv("PULSAR_URL", "pulsar://localhost:6650"),
		IngestTopic:    getEnv("INGEST_TOPIC", "persistent://public/default/ingest.smpp.raw"),
		DLRTopic:       getEnv("DLR_TOPIC", "persistent://public/default/delivery.dlr"),
		IngestSub:      getEnv("INGEST_SUBSCRIPTION", "cdr-generator-ingest"),
		DLRSub:         getEnv("DLR_SUBSCRIPTION", "cdr-generator-dlr"),
		DatabaseDSN:    getEnv("DB_DSN", ""),
		MaxConcurrency: 20,
		HTTPAddr:       getEnv("HTTP_ADDR", ":8080"),
	}

	if cfg.DatabaseDSN == "" {
		return nil, fmt.Errorf("DB_DSN is required")
	}

	if s := os.Getenv("MAX_CONCURRENCY"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("MAX_CONCURRENCY must be a positive integer")
		}
		cfg.MaxConcurrency = n
	}

	return cfg, nil
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
