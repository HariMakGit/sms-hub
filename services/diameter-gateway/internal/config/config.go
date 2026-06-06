package config

import "os"

type Config struct {
	PulsarURL       string
	IngressTopic    string
	HTTPAddr        string
	DiameterAddr    string // TCP listen address for Diameter peers
	OriginHost      string // Diameter Origin-Host (FQDN of this node)
	OriginRealm     string // Diameter Origin-Realm
	DefaultTenantID string
}

func Load() *Config {
	return &Config{
		PulsarURL:       envOr("PULSAR_URL", "pulsar://localhost:6650"),
		IngressTopic:    envOr("INGRESS_TOPIC", "persistent://public/default/carrier.ingress.raw"),
		HTTPAddr:        envOr("HTTP_ADDR", ":8080"),
		DiameterAddr:    envOr("DIAMETER_ADDR", ":3868"),
		OriginHost:      os.Getenv("DIAMETER_ORIGIN_HOST"),
		OriginRealm:     envOr("DIAMETER_ORIGIN_REALM", "smshub.local"),
		DefaultTenantID: envOr("DEFAULT_TENANT_ID", "tenant-001"),
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
