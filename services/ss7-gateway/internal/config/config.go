package config

import (
	"os"
	"strconv"
)

type Config struct {
	PulsarURL       string
	IngressTopic    string
	HTTPAddr        string
	M3UAAddr        string // TCP listen address for M3UA peers (simulates SCTP in local dev)
	PointCode       string // Own SS7 point code (e.g. "1.1.1"); empty = mock mode
	NetworkIndicator int   // 0=international, 2=national
	DefaultTenantID string
}

func Load() *Config {
	return &Config{
		PulsarURL:        envOr("PULSAR_URL", "pulsar://localhost:6650"),
		IngressTopic:     envOr("INGRESS_TOPIC", "persistent://public/default/carrier.ingress.raw"),
		HTTPAddr:         envOr("HTTP_ADDR", ":8080"),
		M3UAAddr:         envOr("M3UA_ADDR", ":2905"),
		PointCode:        os.Getenv("SS7_POINT_CODE"),
		NetworkIndicator: envInt("SS7_NETWORK_INDICATOR", 0),
		DefaultTenantID:  envOr("DEFAULT_TENANT_ID", "tenant-001"),
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
