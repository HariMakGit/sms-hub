package config

import (
	"os"
	"strconv"
)

type Config struct {
	PulsarURL       string
	IngestTopic     string
	HTTPAddr        string
	BotToken        string // TELEGRAM_BOT_TOKEN
	WebhookSecret   string // TELEGRAM_WEBHOOK_SECRET — optional header secret
	UseWebhook      bool   // USE_WEBHOOK (true=webhook, false=long-poll)
	DefaultTenantID string
}

func Load() *Config {
	return &Config{
		PulsarURL:       envOr("PULSAR_URL", "pulsar://localhost:6650"),
		IngestTopic:     envOr("INGEST_TOPIC", "persistent://public/default/ingest.smpp.raw"),
		HTTPAddr:        envOr("HTTP_ADDR", ":8080"),
		BotToken:        os.Getenv("TELEGRAM_BOT_TOKEN"),
		WebhookSecret:   envOr("TELEGRAM_WEBHOOK_SECRET", "dev-webhook-secret"),
		UseWebhook:      envBool("USE_WEBHOOK", true),
		DefaultTenantID: envOr("DEFAULT_TENANT_ID", "tenant-001"),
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
