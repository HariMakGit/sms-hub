package config

import (
	"os"
	"strconv"
)

// Config holds all runtime configuration for the http-gateway service.
type Config struct {
	PulsarURL       string // PULSAR_URL
	IngestTopic     string // INGEST_TOPIC
	AuthServiceURL  string // AUTH_SERVICE_URL (empty = skip auth)
	CDRServiceURL   string // CDR_SERVICE_URL
	HTTPAddr        string // HTTP_ADDR
	DefaultTPS      int    // DEFAULT_TPS
	MaxBatchSize    int    // MAX_BATCH_SIZE
	AuthCacheTTLSec int    // AUTH_CACHE_TTL_SEC
	DefaultTenantID string // DEFAULT_TENANT_ID
}

// Load reads configuration from environment variables, applying defaults where needed.
func Load() *Config {
	return &Config{
		PulsarURL:       envOr("PULSAR_URL", "pulsar://localhost:6650"),
		IngestTopic:     envOr("INGEST_TOPIC", "persistent://public/default/ingest.smpp.raw"),
		AuthServiceURL:  os.Getenv("AUTH_SERVICE_URL"),
		CDRServiceURL:   envOr("CDR_SERVICE_URL", "http://cdr-generator:8080"),
		HTTPAddr:        envOr("HTTP_ADDR", ":8080"),
		DefaultTPS:      envInt("DEFAULT_TPS", 100),
		MaxBatchSize:    envInt("MAX_BATCH_SIZE", 100),
		AuthCacheTTLSec: envInt("AUTH_CACHE_TTL_SEC", 60),
		DefaultTenantID: envOr("DEFAULT_TENANT_ID", "tenant-001"),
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
