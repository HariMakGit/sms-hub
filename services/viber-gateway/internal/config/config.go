package config

import "os"

type Config struct {
	PulsarURL       string
	IngestTopic     string
	HTTPAddr        string
	AuthToken       string // VIBER_AUTH_TOKEN
	BotName         string // VIBER_BOT_NAME
	DefaultTenantID string
}

func Load() *Config {
	return &Config{
		PulsarURL:       envOr("PULSAR_URL", "pulsar://localhost:6650"),
		IngestTopic:     envOr("INGEST_TOPIC", "persistent://public/default/ingest.smpp.raw"),
		HTTPAddr:        envOr("HTTP_ADDR", ":8080"),
		AuthToken:       os.Getenv("VIBER_AUTH_TOKEN"),
		BotName:         envOr("VIBER_BOT_NAME", "SMSHub"),
		DefaultTenantID: envOr("DEFAULT_TENANT_ID", "tenant-001"),
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
