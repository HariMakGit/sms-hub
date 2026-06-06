package config

import (
	"os"
	"strconv"
)

type Config struct {
	PulsarURL          string
	IngestTopic        string
	HTTPAddr           string
	RCSAgentID         string // RCS_AGENT_ID
	RCSAPIKey          string // RCS_API_KEY
	SMSFallbackEnabled bool   // SMS_FALLBACK_ENABLED
	DefaultTenantID    string
}

func Load() *Config {
	return &Config{
		PulsarURL:          envOr("PULSAR_URL", "pulsar://localhost:6650"),
		IngestTopic:        envOr("INGEST_TOPIC", "persistent://public/default/ingest.smpp.raw"),
		HTTPAddr:           envOr("HTTP_ADDR", ":8080"),
		RCSAgentID:         os.Getenv("RCS_AGENT_ID"),
		RCSAPIKey:          os.Getenv("RCS_API_KEY"),
		SMSFallbackEnabled: envBool("SMS_FALLBACK_ENABLED", true),
		DefaultTenantID:    envOr("DEFAULT_TENANT_ID", "tenant-001"),
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}
