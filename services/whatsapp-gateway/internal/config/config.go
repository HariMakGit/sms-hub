package config

import "os"

type Config struct {
	PulsarURL       string
	IngestTopic     string
	HTTPAddr        string
	AccessToken     string // WHATSAPP_ACCESS_TOKEN — Meta Graph API bearer token
	PhoneNumberID   string // WHATSAPP_PHONE_NUMBER_ID — sender phone number ID
	VerifyToken     string // WHATSAPP_VERIFY_TOKEN — webhook verification secret
	DefaultTenantID string
}

func Load() *Config {
	return &Config{
		PulsarURL:       envOr("PULSAR_URL", "pulsar://localhost:6650"),
		IngestTopic:     envOr("INGEST_TOPIC", "persistent://public/default/ingest.smpp.raw"),
		HTTPAddr:        envOr("HTTP_ADDR", ":8080"),
		AccessToken:     os.Getenv("WHATSAPP_ACCESS_TOKEN"),
		PhoneNumberID:   os.Getenv("WHATSAPP_PHONE_NUMBER_ID"),
		VerifyToken:     envOr("WHATSAPP_VERIFY_TOKEN", "dev-verify-token"),
		DefaultTenantID: envOr("DEFAULT_TENANT_ID", "tenant-001"),
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
